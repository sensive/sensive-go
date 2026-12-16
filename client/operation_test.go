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

package sensiveclient

import (
	"testing"

	accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// generated is a file as a deployment generates one for an application: a
// message for each type of resource, and one for each operation.
//
//	message Function {
//	  option (catalog_type) = "lambda.amazonaws.com/Function";
//	  message Variables { string account = 1; string region = 2; string function = 3; }
//	  message PartialArn { string partial_arn = 1; string region = 2; }
//	  oneof form { Variables variables = 1; string arn = 2; PartialArn partial_arn = 3; }
//	}
//	message Layer {
//	  option (catalog_type) = "lambda.amazonaws.com/Layer";
//	  message Variables { string layer = 1; }
//	  oneof form { Variables variables = 1; string arn = 2; }
//	}
//	message GetFunction {
//	  option (catalog_operation) = {application: "aws-lambda", operation: "GetFunction"};
//	  Function resource = 1;
//	}
//	message Attach {
//	  option (catalog_operation) = {application: "aws-lambda", operation: "layers.attach"};
//	  message Extra { oneof type { Function function = 1; Layer layer = 2; } }
//	  Function destination = 1;
//	  repeated Layer source = 2;
//	  oneof resource { Function function = 3; Layer layer = 4; }
//	  repeated Extra extra = 5;
//	}
func generated(t *testing.T) protoreflect.FileDescriptor {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	msg := descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	text := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(number), Type: str}
	}
	of := func(name string, number int32, typeName string) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(number), Type: msg, TypeName: proto.String(typeName)}
	}
	in := func(field *descriptorpb.FieldDescriptorProto, oneof int32) *descriptorpb.FieldDescriptorProto {
		field.OneofIndex = proto.Int32(oneof)
		return field
	}
	repeated := func(field *descriptorpb.FieldDescriptorProto) *descriptorpb.FieldDescriptorProto {
		field.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
		return field
	}
	typed := func(name string) *descriptorpb.MessageOptions {
		options := &descriptorpb.MessageOptions{}
		proto.SetExtension(options, accessv2.E_CatalogType, name)
		return options
	}
	operation := func(name string) *descriptorpb.MessageOptions {
		options := &descriptorpb.MessageOptions{}
		proto.SetExtension(options, accessv2.E_CatalogOperation, &accessv2.CatalogOperation{
			Application: "aws-lambda",
			Operation:   name,
		})
		return options
	}
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:       proto.String("sensive/catalog/aws_lambda.proto"),
		Package:    proto.String("sensive.catalog.aws_lambda"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"sensive/access/v2/catalog.proto"},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name:    proto.String("Function"),
				Options: typed("lambda.amazonaws.com/Function"),
				NestedType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("Variables"), Field: []*descriptorpb.FieldDescriptorProto{text("account", 1), text("region", 2), text("function", 3)}},
					{Name: proto.String("PartialArn"), Field: []*descriptorpb.FieldDescriptorProto{text("partial_arn", 1), text("region", 2)}},
				},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("form")}},
				Field: []*descriptorpb.FieldDescriptorProto{
					in(of("variables", 1, ".sensive.catalog.aws_lambda.Function.Variables"), 0),
					in(text("arn", 2), 0),
					in(of("partial_arn", 3, ".sensive.catalog.aws_lambda.Function.PartialArn"), 0),
				},
			},
			{
				Name:    proto.String("Layer"),
				Options: typed("lambda.amazonaws.com/Layer"),
				NestedType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("Variables"), Field: []*descriptorpb.FieldDescriptorProto{text("layer", 1)}},
				},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("form")}},
				Field: []*descriptorpb.FieldDescriptorProto{
					in(of("variables", 1, ".sensive.catalog.aws_lambda.Layer.Variables"), 0),
					in(text("arn", 2), 0),
				},
			},
			{
				Name:    proto.String("GetFunction"),
				Options: operation("GetFunction"),
				Field:   []*descriptorpb.FieldDescriptorProto{of("resource", 1, ".sensive.catalog.aws_lambda.Function")},
			},
			{
				Name:    proto.String("Attach"),
				Options: operation("layers.attach"),
				NestedType: []*descriptorpb.DescriptorProto{{
					Name:      proto.String("Extra"),
					OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("type")}},
					Field: []*descriptorpb.FieldDescriptorProto{
						in(of("function", 1, ".sensive.catalog.aws_lambda.Function"), 0),
						in(of("layer", 2, ".sensive.catalog.aws_lambda.Layer"), 0),
					},
				}},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("resource")}},
				Field: []*descriptorpb.FieldDescriptorProto{
					of("destination", 1, ".sensive.catalog.aws_lambda.Function"),
					repeated(of("source", 2, ".sensive.catalog.aws_lambda.Layer")),
					in(of("function", 3, ".sensive.catalog.aws_lambda.Function"), 0),
					in(of("layer", 4, ".sensive.catalog.aws_lambda.Layer"), 0),
					repeated(of("extra", 5, ".sensive.catalog.aws_lambda.Attach.Extra")),
				},
			},
			{
				Name:    proto.String("UnspecifiedOperation"),
				Options: operation(""),
				NestedType: []*descriptorpb.DescriptorProto{{
					Name:      proto.String("Resource"),
					OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("type")}},
					Field: []*descriptorpb.FieldDescriptorProto{
						in(of("function", 1, ".sensive.catalog.aws_lambda.Function"), 0),
						in(of("layer", 2, ".sensive.catalog.aws_lambda.Layer"), 0),
					},
				}},
				Field: []*descriptorpb.FieldDescriptorProto{
					repeated(of("resources", 1, ".sensive.catalog.aws_lambda.UnspecifiedOperation.Resource")),
				},
			},
		},
	}, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// filled is a message of the generated file, from its text.
func filled(t *testing.T, name protoreflect.Name, text string) proto.Message {
	t.Helper()
	message := dynamicpb.NewMessage(generated(t).Messages().ByName(name))
	if err := prototext.Unmarshal([]byte(text), message); err != nil {
		t.Fatal(err)
	}
	return message
}

// called is the operation an action names, which every test expects.
func called(t *testing.T, action *accessv2.Action) *accessv2.OperationCall {
	t.Helper()
	call := action.GetOperation()
	if call == nil {
		t.Fatalf("the action names no operation: %v", action)
	}
	return call
}

func want(t *testing.T, got *accessv2.OperationCall, text string) {
	t.Helper()
	expected := &accessv2.OperationCall{}
	if err := prototext.Unmarshal([]byte(text), expected); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(got, expected) {
		t.Errorf("got\n%s\nwant\n%s", prototext.Format(got), prototext.Format(expected))
	}
}

func TestOperationNamesTheOperationAndEachFormOfAResource(t *testing.T) {
	for name, form := range map[string]struct{ given, target string }{
		"its variables": {
			`variables {account: "111122223333" region: "us-east-1" function: "resize"}`,
			`variables {key: "account" value: "111122223333"} variables {key: "region" value: "us-east-1"} variables {key: "function" value: "resize"}`,
		},
		"an alias": {
			`arn: "arn:aws:lambda:us-east-1:111122223333:function:resize"`,
			`alias {name: "arn" value: "arn:aws:lambda:us-east-1:111122223333:function:resize"}`,
		},
		"an alias with the variables it leaves out": {
			`partial_arn {partial_arn: "111122223333:function:resize" region: "us-east-1"}`,
			`alias {name: "partial_arn" value: "111122223333:function:resize"} variables {key: "region" value: "us-east-1"}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			action := Operation(filled(t, "GetFunction", `resource {`+form.given+`}`))
			want(t, called(t, action), `
				application: "aws-lambda" operation: "GetFunction"
				targets {label: "resource" type: "lambda.amazonaws.com/Function" `+form.target+`}`)
		})
	}
}

func TestOperationTakesEachPartOfAnOperation(t *testing.T) {
	action := Operation(filled(t, "Attach", `
		destination {arn: "arn:f"}
		source {arn: "arn:one"}
		source {variables {layer: "two"}}
		layer {arn: "arn:chosen"}
		extra {function {arn: "arn:extra"}}
		extra {layer {arn: "arn:more"}}`))
	want(t, called(t, action), `
		application: "aws-lambda" operation: "layers.attach"
		targets {label: "destination" type: "lambda.amazonaws.com/Function" alias {name: "arn" value: "arn:f"}}
		targets {label: "source" type: "lambda.amazonaws.com/Layer" alias {name: "arn" value: "arn:one"}}
		targets {label: "source" type: "lambda.amazonaws.com/Layer" variables {key: "layer" value: "two"}}
		targets {label: "resource" type: "lambda.amazonaws.com/Layer" alias {name: "arn" value: "arn:chosen"}}
		targets {label: "extra" type: "lambda.amazonaws.com/Function" alias {name: "arn" value: "arn:extra"}}
		targets {label: "extra" type: "lambda.amazonaws.com/Layer" alias {name: "arn" value: "arn:more"}}`)
}

func TestOperationOfResourcesUnderNoOperationNamesNone(t *testing.T) {
	action := Operation(filled(t, "UnspecifiedOperation", `
		resources {function {arn: "arn:f"}}
		resources {layer {variables {layer: "two"}}}`))
	call := called(t, action)
	if call.Operation != nil {
		t.Errorf("the call names the operation %q", call.GetOperation())
	}
	want(t, call, `
		application: "aws-lambda"
		targets {label: "resources" type: "lambda.amazonaws.com/Function" alias {name: "arn" value: "arn:f"}}
		targets {label: "resources" type: "lambda.amazonaws.com/Layer" variables {key: "layer" value: "two"}}`)
}

func TestOperationLeavesOutAPartThatIsNotSet(t *testing.T) {
	want(t, called(t, Operation(filled(t, "GetFunction", ``))), `application: "aws-lambda" operation: "GetFunction"`)
}

// A resource with no form set is sent as it is, for the checker to reject:
// a check that names a resource and not which one is a mistake to surface.
func TestOperationSendsAResourceWithNoFormForTheCheckerToReject(t *testing.T) {
	want(t, called(t, Operation(filled(t, "GetFunction", `resource {}`))), `
		application: "aws-lambda" operation: "GetFunction"
		targets {label: "resource" type: "lambda.amazonaws.com/Function"}`)
}

func TestOperationOfAMessageThatIsNoOperationNamesNothing(t *testing.T) {
	for name, message := range map[string]proto.Message{
		"another message": &accessv2.Principal{Email: proto.String("jane@acme.com")},
		"nil":             nil,
	} {
		t.Run(name, func(t *testing.T) {
			want(t, called(t, Operation(message)), ``)
		})
	}
}
