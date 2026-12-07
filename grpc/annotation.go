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
	"errors"
	"fmt"
	"slices"
	"strings"

	accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
	taxonomyv1 "github.com/sensive/sensive-go/client/gen/sensive/taxonomy/v1"
	sensivev1 "github.com/sensive/sensive-go/grpc/gen/sensive/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Metadata keys the runtime reads and writes, the gRPC spelling of the
// headers the HTTP SDKs use.
const (
	// ContextTokenKey carries the caller's context token, opaque to the
	// service, into a call and from hop to hop.
	ContextTokenKey = "sensive-context-token"
	// DecisionTokenKey carries the checker's signed decision token back as
	// response header metadata, on allow and deny alike, so a client can
	// tell "checked" from "no Sensive coverage".
	DecisionTokenKey = "sensive-decision-token"
)

// Annotation is what a method's Sensive options say, validated: everything
// the access check needs except the facts of one call.
type Annotation struct {
	// FullMethod is the method in gRPC's spelling, `/pkg.Service/Method`.
	FullMethod string
	// Input is the request message's full name.
	Input protoreflect.FullName
	// Streaming is set for a client- or server-streaming method, which is
	// gated at open, before any message.
	Streaming bool

	// Application and Categories come from the service's option, or the
	// file's default.
	Application string
	Categories  []string
	// Capability is what the operation does with data.
	Capability *taxonomyv1.CapabilityDescriptors
	// Subjects is who the data is about, and SourceDetails who produced it,
	// present only when the sources include the application's user. Each is
	// empty for a method that does not declare it.
	Subjects      []taxonomyv1.Subject_Value
	SourceDetails []taxonomyv1.SourceDetail_Value
}

// Request is the access check for one call of the annotated method: the
// principal, the call as it arrived, and what the method declares about
// it. The client adds the environment, from
// SENSIVE_ENVIRONMENT.
func (a *Annotation) Request(principal *accessv2.Principal, call *accessv2.GrpcRequest) *accessv2.CheckAccessRequest {
	usage := &taxonomyv1.UsageDescriptors{}
	if len(a.Subjects) > 0 {
		usage.Subjects = slices.Clone(a.Subjects)
	}
	if len(a.SourceDetails) > 0 {
		usage.SourceDetails = slices.Clone(a.SourceDetails)
	}
	return &accessv2.CheckAccessRequest{
		Principal: principal,
		Action:    &accessv2.Action{Protocol: &accessv2.Action_Grpc{Grpc: call}},
		Annotations: &accessv2.Annotations{
			Application: proto.String(a.Application),
			Capability:  proto.CloneOf(a.Capability),
			Categories:  slices.Clone(a.Categories),
			Usage:       usage,
		},
	}
}

// Lookup finds the annotation of a method by its gRPC full name, in the
// descriptors the generated code registered. It returns nil for a method
// with no `operation` option, which is not gated, and for a method the
// registry does not know, which a server cannot be serving through
// generated code. An invalid annotation is an error.
func Lookup(fullMethod string) (*Annotation, error) {
	name := fullNameOf(fullMethod)
	desc, err := protoregistry.GlobalFiles.FindDescriptorByName(name)
	if errors.Is(err, protoregistry.NotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sensive: %s: %w", fullMethod, err)
	}
	method, ok := desc.(protoreflect.MethodDescriptor)
	if !ok {
		return nil, fmt.Errorf("sensive: %s names a %T, not a method", fullMethod, desc)
	}
	return annotationOf(method)
}

// fullNameOf turns gRPC's `/pkg.Service/Method` into the protobuf full
// name `pkg.Service.Method`.
func fullNameOf(fullMethod string) protoreflect.FullName {
	return protoreflect.FullName(strings.ReplaceAll(strings.TrimPrefix(fullMethod, "/"), "/", "."))
}

// callOf is the gRPC call a full method name names: the service and the
// method of `/pkg.Service/Method`, the form grpc-go gives an interceptor.
// The interceptor adds the authority, the metadata and the message where
// the call has them.
func callOf(fullMethod string) *accessv2.GrpcRequest {
	name := strings.TrimPrefix(fullMethod, "/")
	service, method, _ := strings.Cut(name, "/")
	return &accessv2.GrpcRequest{Service: proto.String(service), Method: proto.String(method)}
}

// grpcMethodOf turns a method descriptor's full name into gRPC's spelling.
func grpcMethodOf(method protoreflect.MethodDescriptor) string {
	return "/" + string(method.Parent().FullName()) + "/" + string(method.Name())
}

// annotationOf reads and validates one method's options. Nil, nil for a
// method with no `operation` option.
func annotationOf(method protoreflect.MethodDescriptor) (*Annotation, error) {
	methodOpts := method.Options()
	if methodOpts == nil || !proto.HasExtension(methodOpts, sensivev1.E_Operation) {
		return nil, nil
	}
	op, _ := proto.GetExtension(methodOpts, sensivev1.E_Operation).(*sensivev1.Operation)
	full := grpcMethodOf(method)
	fail := func(format string, args ...any) error {
		return fmt.Errorf("sensive: %s: %s", full, fmt.Sprintf(format, args...))
	}

	ann := &Annotation{
		FullMethod: full,
		Input:      method.Input().FullName(),
		Streaming:  method.IsStreamingClient() || method.IsStreamingServer(),
	}

	// The application: the service's, else the file's default.
	service := method.Parent().(protoreflect.ServiceDescriptor)
	var app *sensivev1.Application
	if o := service.Options(); o != nil && proto.HasExtension(o, sensivev1.E_Application) {
		app, _ = proto.GetExtension(o, sensivev1.E_Application).(*sensivev1.Application)
	} else if o := service.ParentFile().Options(); o != nil && proto.HasExtension(o, sensivev1.E_DefaultApplication) {
		app, _ = proto.GetExtension(o, sensivev1.E_DefaultApplication).(*sensivev1.Application)
	}
	if app == nil || strings.TrimSpace(app.GetName()) == "" {
		return nil, fail("no application: the service has no `application` option and its file no `default_application`")
	}
	ann.Application = app.GetName()
	ann.Categories = app.GetCategories()

	// The capability descriptors: every set non-empty. An SDK route
	// declares every dimension, so each is required here although the wire
	// lets a caller omit what it does not know.
	cap := op.GetCapability()
	if cap == nil {
		return nil, fail("`capability` is not set")
	}
	if err := checkSet(cap.GetSources()); err != nil {
		return nil, fail("capability.sources %v", err)
	}
	if err := checkSet(cap.GetSemanticRoles()); err != nil {
		return nil, fail("capability.semantic_roles %v", err)
	}
	if err := checkSet(cap.GetActionTypes()); err != nil {
		return nil, fail("capability.action_types %v", err)
	}
	ann.Capability = proto.CloneOf(cap)

	// The usage descriptors: optional, as each of its sets is, and never
	// the environment. The two rules here are the checker's own: NONE
	// stands alone among the subjects, and source details appear only
	// beside the application's user as a source.
	usage := op.GetUsage()
	if usage != nil && usage.Environment != nil {
		return nil, fail("usage.environment is set on the method; the environment is the deployment's configuration")
	}
	if subjects := usage.GetSubjects(); len(subjects) > 0 {
		if err := checkSet(subjects); err != nil {
			return nil, fail("usage.subjects %v", err)
		}
		if len(subjects) > 1 && slices.Contains(subjects, taxonomyv1.Subject_NONE) {
			return nil, fail("usage.subjects: NONE is exclusive and cannot appear beside another subject")
		}
		ann.Subjects = slices.Clone(subjects)
	}
	if details := usage.GetSourceDetails(); len(details) > 0 {
		if !slices.Contains(cap.GetSources(), taxonomyv1.Source_APPLICATION_USER) {
			return nil, fail("usage.source_details is set but capability.sources has no APPLICATION_USER, whose subcategory it is")
		}
		if err := checkSet(details); err != nil {
			return nil, fail("usage.source_details %v", err)
		}
		ann.SourceDetails = slices.Clone(details)
	}
	return ann, nil
}

// checkSet holds one of an annotation's sets to what every SDK requires of
// a route's: at least one value, each a value the taxonomy defines, none
// repeated.
func checkSet[E interface {
	~int32
	protoreflect.Enum
}](values []E) error {
	if len(values) == 0 {
		return errors.New("is empty; every set declares at least one value")
	}
	seen := map[E]bool{}
	for _, v := range values {
		value := v.Descriptor().Values().ByNumber(v.Number())
		switch {
		case value == nil:
			return fmt.Errorf("has the unknown value %d", v.Number())
		case v.Number() == 0:
			return fmt.Errorf("has %s, which names no value", value.Name())
		case seen[v]:
			return fmt.Errorf("repeats %s", value.Name())
		}
		seen[v] = true
	}
	return nil
}
