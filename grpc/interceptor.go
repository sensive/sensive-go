// Copyright 2026 Sensive, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package sensivegrpc is Sensive access control for Go gRPC services.
//
// A service declares what each of its methods does with data as Sensive
// options in its own .proto files (the sensive.v1 annotations). The server
// interceptors here read those options off the method descriptor for each
// call, identify the internal actor behind the call with the application's
// principal resolver, build the access-check request from the call as it
// arrived (its service and method, its authority, its metadata and its
// request message) and ask the Dynamic Access Checker. A method with no annotation is not gated, as a route
// without a `secured()` wrapper is not in the other Sensive SDKs.
//
// The dividing line is whether an internal actor was identified. No actor:
// the call passes untouched and the checker is never contacted. An actor:
// the interceptor asks the client (github.com/sensive/sensive-go/client), and lets
// the call through or refuses it as the client's result says. The client
// alone decides what a check returns, from the mode the environment sets:
// in ENFORCED mode a failure to get a decision denies, so a checker outage
// degrades internal tooling and never the product.
//
// The caller's context token arrives as the call metadata
// ContextTokenKey, and the client interceptors carry it hop to hop.
// The checker's decision token goes back as the response header metadata
// DecisionTokenKey, on allow and deny alike, and on deny also in the
// PermissionDenied status's details, where it survives a chain of callers.
package sensivegrpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	sensiveclient "github.com/sensive/sensive-go/client"
	accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// ErrorDomain is the domain of the ErrorInfo detail a denial carries.
const ErrorDomain = "sensive.ai"

// The reasons a denial's ErrorInfo detail gives.
const (
	// ReasonDenied is the checker's decision: DENY. The detail's metadata
	// carries the decision token under DecisionTokenKey.
	ReasonDenied = "ACCESS_DENIED"
	// ReasonCheckerUnavailable is a check that could not complete: the
	// checker unreachable, timed out, or answering with an error or without
	// a decision.
	ReasonCheckerUnavailable = "CHECKER_UNAVAILABLE"
	// ReasonMisconfigured is a method whose annotation the runtime could
	// not use. Verify reports it at startup; per call it denies.
	ReasonMisconfigured = "MISCONFIGURED"
)

// Interceptor gates a server's annotated methods. Build one with New, give
// its Unary and Stream interceptors to the server, and call Verify once
// the services are registered.
type Interceptor struct {
	checker  sensiveclient.AccessChecker
	resolver PrincipalResolver
	log      *slog.Logger
	// noMetadata sends none of a call's metadata, and omitted the keys left
	// out of what is sent; noBody sends no request message.
	noMetadata bool
	omitted    map[string]bool
	noBody     bool
	// own is the client the interceptor built, which Close closes; nil when
	// the configuration gave one.
	own *sensiveclient.Client
}

// Option configures an Interceptor.
type Option func(*Interceptor) error

// WithoutMetadata leaves a call's metadata out of its check: the keys
// named, or all of it when none is named. By default a check carries
// every key but those that hold a credential (credentialKeys), so name
// here any other key that carries a secret in this service, such as an
// API key header of its own.
func WithoutMetadata(keys ...string) Option {
	return func(i *Interceptor) error {
		if len(keys) == 0 {
			i.noMetadata = true
		}
		for _, key := range keys {
			i.omitted[strings.ToLower(key)] = true
		}
		return nil
	}
}

// WithoutBody leaves a call's request message out of its check. By
// default a unary call's check carries the message as the client sent it,
// where the checker reads what the call is on; a message over
// maxBodyBytes is left out whatever this says.
func WithoutBody() Option {
	return func(i *Interceptor) error {
		i.noBody = true
		return nil
	}
}

// credentialKeys are the metadata keys a check never carries, since each
// holds a credential: the checker refuses a check that carries one.
var credentialKeys = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"cookie":              true,
	ContextTokenKey:       true,
}

// maxBodyBytes is the largest request message a check carries: half of
// the 64 KiB the checker takes in one check, which leaves the other half
// for the rest of it. A larger message is left out, never cut short,
// since part of a message cannot be read.
const maxBodyBytes = 32 * 1024

// New builds an Interceptor from the configuration and the options.
func New(cfg Config, opts ...Option) (*Interceptor, error) {
	if cfg.PrincipalResolver == nil {
		return nil, errors.New("sensive: a principal resolver is required; it is what keeps the product's traffic outside Sensive's path")
	}
	if cfg.Checker == nil {
		return nil, errors.New("sensive: a checker is required: a client from sensiveclient.FromEnv, or use sensivegrpc.FromEnv, which builds one")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	i := &Interceptor{checker: cfg.Checker, resolver: cfg.PrincipalResolver, log: cfg.Logger, omitted: map[string]bool{}}
	for _, opt := range opts {
		if err := opt(i); err != nil {
			return nil, err
		}
	}
	return i, nil
}

// Close closes the client FromEnv built for the interceptor, waiting for
// the LOG_ONLY checks still in flight; a client the configuration gave is
// its owner's to close. Call it when the server has stopped.
func (i *Interceptor) Close() error {
	if i.own == nil {
		return nil
	}
	return i.own.Close()
}

// Unary is the server interceptor for unary methods.
func (i *Interceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := i.decide(ctx, info.FullMethod, req); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// Stream is the server interceptor for streaming methods. A stream is
// checked at open, before any message, so its check carries none.
func (i *Interceptor) Stream() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := i.decide(ss.Context(), info.FullMethod, nil); err != nil {
			return err
		}
		return handler(srv, ss)
	}
}

// decide is the gate: nil lets the call through, an error is the status to
// return instead. Every call to an annotated method with an actor behind it
// is decided by the client, including one whose check cannot be built. A
// call with no actor behind it is the product's own traffic, and passes
// untouched whatever the method's annotation, even an invalid one.
func (i *Interceptor) decide(ctx context.Context, fullMethod string, req any) error {
	ann, err := Lookup(fullMethod)
	if ann == nil && err == nil {
		return nil
	}

	md, _ := metadata.FromIncomingContext(ctx)
	principal := i.resolve(ctx, md, fullMethod)
	if principal == nil {
		return nil
	}
	if err != nil {
		return i.failed(fullMethod, ReasonMisconfigured, fmt.Errorf("the method's annotation is invalid: %w", err))
	}

	check := ann.Request(principal, i.call(fullMethod, md, req))
	if values := md.Get(ContextTokenKey); len(values) > 0 && values[0] != "" {
		check.ContextToken = proto.String(values[0])
	}
	result := i.checker.CheckAccess(ctx, check)
	if result.DecisionToken != "" {
		if err := grpc.SetHeader(ctx, metadata.Pairs(DecisionTokenKey, result.DecisionToken)); err != nil {
			i.log.Warn("sensive: could not set the decision token header", "method", fullMethod, "error", err)
		}
	}
	switch {
	case result.Allowed():
		return nil
	case result.Source == sensiveclient.SourceChecker:
		i.log.Info("sensive_denied", "method", fullMethod, "principal", principal.GetEmail())
		return denied(ReasonDenied, result.DecisionToken)
	default:
		i.log.Error("sensive: access check failed; denying", "method", fullMethod,
			"source", result.Source, "error", result.Err)
		return denied(ReasonCheckerUnavailable, "")
	}
}

// failed is the gate for a check that could not be built: the client's
// result for it, which denies in ENFORCED mode, with the reason given.
func (i *Interceptor) failed(fullMethod, reason string, cause error) error {
	if i.checker.Failed(cause).Allowed() {
		return nil
	}
	i.log.Error("sensive: denying a call whose check could not be built", "method", fullMethod, "reason", reason, "error", cause)
	return denied(reason, "")
}

// call is the gRPC call a check carries, as it arrived: the service and
// the method, the authority when the transport gave one, the metadata
// without its credentials, and a unary call's request message.
func (i *Interceptor) call(fullMethod string, md metadata.MD, req any) *accessv2.GrpcRequest {
	call := callOf(fullMethod)
	if values := md.Get(":authority"); len(values) > 0 && values[0] != "" {
		call.Authority = proto.String(values[0])
	}
	if !i.noMetadata {
		for key, values := range md {
			// A pseudo-header is the transport's, not the call's metadata.
			if strings.HasPrefix(key, ":") || credentialKeys[key] || i.omitted[key] {
				continue
			}
			if call.Metadata == nil {
				call.Metadata = map[string]string{}
			}
			call.Metadata[key] = strings.Join(values, ",")
		}
	}
	if msg, ok := req.(proto.Message); ok && !i.noBody {
		if body, err := proto.Marshal(msg); err == nil && len(body) <= maxBodyBytes {
			call.Body = body
		}
	}
	return call
}

// resolve runs the principal resolver, treating a panic as no principal.
func (i *Interceptor) resolve(ctx context.Context, md metadata.MD, fullMethod string) (principal *accessv2.Principal) {
	defer func() {
		if r := recover(); r != nil {
			i.log.Error("sensive: principal resolver panicked; bypassing. A call that fails classification is never gated: fix the resolver", "method", fullMethod, "panic", r)
			principal = nil
		}
	}()
	return i.resolver(ctx, md, fullMethod)
}

// The message each reason's status carries: what a human reading the error
// sees first, before the detail.
var reasonMessages = map[string]string{
	ReasonDenied:             "denied by Sensive access policy",
	ReasonCheckerUnavailable: "Sensive access check could not complete",
	ReasonMisconfigured:      "Sensive gating of this method is misconfigured",
}

// denied is the PermissionDenied status a gated call fails with, carrying
// the reason and, for the checker's own denial, the decision token in an
// ErrorInfo detail.
func denied(reason, decisionToken string) error {
	st := status.New(codes.PermissionDenied, reasonMessages[reason])
	info := &errdetails.ErrorInfo{Reason: reason, Domain: ErrorDomain}
	if decisionToken != "" {
		info.Metadata = map[string]string{DecisionTokenKey: decisionToken}
	}
	if detailed, err := st.WithDetails(info); err == nil {
		st = detailed
	}
	return st.Err()
}

// Denial reads the Sensive detail off a status error: the reason, and the
// decision token when the checker denied. ok is false for an error that is
// not a Sensive denial.
func Denial(err error) (reason, decisionToken string, ok bool) {
	st, isStatus := status.FromError(err)
	if !isStatus || st.Code() != codes.PermissionDenied {
		return "", "", false
	}
	for _, d := range st.Details() {
		if info, isInfo := d.(*errdetails.ErrorInfo); isInfo && info.GetDomain() == ErrorDomain {
			return info.GetReason(), info.GetMetadata()[DecisionTokenKey], true
		}
	}
	return "", "", false
}

// Verify checks a server's registered services against the annotations,
// once, after registration and before serving: every annotation is valid.
// It logs one line of coverage naming the methods that are not gated, so a
// gap is seen rather than discovered. Returns every problem found, joined.
func (i *Interceptor) Verify(srv *grpc.Server) error {
	var problems []error
	var ungated, gated []string

	for serviceName, info := range srv.GetServiceInfo() {
		for _, m := range info.Methods {
			fullMethod := "/" + serviceName + "/" + m.Name
			ann, err := Lookup(fullMethod)
			if err != nil {
				problems = append(problems, err)
				continue
			}
			if ann == nil {
				ungated = append(ungated, fullMethod)
				continue
			}
			gated = append(gated, fullMethod)
		}
	}

	sort.Strings(ungated)
	sort.Strings(gated)
	i.log.Info("sensive_coverage", "gated", len(gated), "ungated", len(ungated), "ungated_methods", ungated)
	return errors.Join(problems...)
}

// UnaryClient propagates an incoming context token to outgoing unary
// calls, so a service that calls another on behalf of the same caller
// carries the context token with it, as it carries the caller's identity.
func UnaryClient() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return invoker(propagate(ctx), method, req, reply, cc, opts...)
	}
}

// StreamClient is UnaryClient for streaming calls.
func StreamClient() grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return streamer(propagate(ctx), desc, cc, method, opts...)
	}
}

// propagate copies the incoming context token to the outgoing
// metadata, unless the caller already set one.
func propagate(ctx context.Context) context.Context {
	if out, ok := metadata.FromOutgoingContext(ctx); ok && len(out.Get(ContextTokenKey)) > 0 {
		return ctx
	}
	in, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx
	}
	values := in.Get(ContextTokenKey)
	if len(values) == 0 {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, ContextTokenKey, values[0])
}
