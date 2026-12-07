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

package sensivegrpc

import (
	"context"
	"log/slog"

	sensiveclient "github.com/sensive/sensive-go/client"
	accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
	"google.golang.org/grpc/metadata"
)

// PrincipalResolver answers one question about an incoming call: is there
// an employee or internal AI agent behind it that Sensive should gate, and
// who? It returns the check's principal, with what the service verified of
// it (the email, and the issuer and claims of its credential), or nil for
// everything else, on which the interceptor bypasses and the checker is
// never contacted.
//
// Rules for implementations, the same as every Sensive SDK's: return a
// principal only on positive recognition of an internal one, from a
// verified source such as claims an authentication interceptor already
// checked; never classify on the absence of a field; stay synchronous and
// do no I/O, since the resolver runs on every call including all of the
// product's traffic. A panic is recovered and treated as no principal.
type PrincipalResolver func(ctx context.Context, md metadata.MD, fullMethod string) *accessv2.Principal

// Config is what code configures: the principal resolver, the client the
// interceptor asks, and its logger. Everything about the deployment, the
// checker, the environment, the timeout and the mode, is the client's,
// read from the environment every Sensive SDK reads (the client module's
// README, "Configuration"). What each method does with data is declared
// in the service's own proto options.
type Config struct {
	// PrincipalResolver classifies each call. Required.
	PrincipalResolver PrincipalResolver
	// Checker is the client the interceptor asks: a sensiveclient.Client from
	// sensiveclient.FromEnv, shared with other code or built with gRPC dial
	// options of its own, or a stand-in for tests. Required; FromEnv builds
	// one.
	Checker sensiveclient.AccessChecker
	// Logger receives the interceptor's log lines. Defaults to slog's.
	Logger *slog.Logger
}

// FromEnv builds the interceptor from the service's identity, the
// principal resolver and the options, with the
// client the environment configures (sensiveclient.FromEnv), which the
// interceptor closes: an environment the client cannot read is an error
// naming the variable.
func FromEnv(identity sensiveclient.Identity, resolver PrincipalResolver, opts ...Option) (*Interceptor, error) {
	client, err := sensiveclient.FromEnv(identity)
	if err != nil {
		return nil, err
	}
	i, err := New(Config{PrincipalResolver: resolver, Checker: client}, opts...)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	i.own = client
	return i, nil
}
