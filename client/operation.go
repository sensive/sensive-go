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
	accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Operation returns the Action for a check of an operation from the
// Sensive catalog. The message is one generated from the .proto file your
// Sensive deployment provides for the operation's application:
//
//	result := client.CheckAccess(ctx, &accessv2.CheckAccessRequest{
//	    Principal: principal,
//	    Action: sensiveclient.Operation(&awss3.GetObject{
//	        Resource: &awss3.Object{
//	            Form: &awss3.Object_Arn{Arn: arn},
//	        },
//	    }),
//	})
//
// Each file also has the message UnspecifiedOperation, for resources of
// the application where no operation in the file says what is being done
// with them. The check then names the resources and no operation.
//
// The checker rejects a check whose resource is not fully identified, and
// one whose message was not generated from such a file.
func Operation(message proto.Message) *accessv2.Action {
	call := &accessv2.OperationCall{}
	if message != nil {
		reflected := message.ProtoReflect()
		if named, ok := proto.GetExtension(reflected.Descriptor().Options(), accessv2.E_CatalogOperation).(*accessv2.CatalogOperation); ok && named != nil {
			call.Application = proto.String(named.GetApplication())
			// The message for resources under no operation names none.
			if named.GetOperation() != "" {
				call.Operation = proto.String(named.GetOperation())
			}
		}
		// Each field that is set is a part of the operation, in the
		// message's order. A part that takes several types is a oneof named
		// for the part, whose member that is set says which type.
		fields := reflected.Descriptor().Fields()
		for i := 0; i < fields.Len(); i++ {
			field := fields.Get(i)
			if field.Message() == nil || field.IsMap() || !reflected.Has(field) {
				continue
			}
			label := string(field.Name())
			if choice := field.ContainingOneof(); choice != nil && !choice.IsSynthetic() {
				label = string(choice.Name())
			}
			value := reflected.Get(field)
			if field.IsList() {
				list := value.List()
				for at := 0; at < list.Len(); at++ {
					call.Targets = appendTarget(call.Targets, label, list.Get(at).Message())
				}
				continue
			}
			call.Targets = appendTarget(call.Targets, label, value.Message())
		}
	}
	return &accessv2.Action{Protocol: &accessv2.Action_Operation{Operation: call}}
}

// appendTarget adds the resource a message of a generated operation holds
// under a label: the message of a type of resource, or, where a part takes
// a list of several types, the message that holds one of them.
func appendTarget(targets []*accessv2.OperationTarget, label string, resource protoreflect.Message) []*accessv2.OperationTarget {
	if typeName(resource) == "" {
		choice := resource.Descriptor().Oneofs().ByName("type")
		if choice == nil {
			return targets
		}
		chosen := resource.WhichOneof(choice)
		if chosen == nil || chosen.Message() == nil {
			return targets
		}
		resource = resource.Get(chosen).Message()
	}
	target := &accessv2.OperationTarget{
		Label: proto.String(label),
		Type:  proto.String(typeName(resource)),
	}
	// The resource is in the form that is set: the type's variables, one
	// of its aliases, or an alias with the variables it leaves out, which
	// is a message holding the alias's text in the field of its name.
	if forms := resource.Descriptor().Oneofs().ByName("form"); forms != nil {
		if form := resource.WhichOneof(forms); form != nil {
			switch {
			case form.Kind() == protoreflect.StringKind:
				target.Alias = &accessv2.TargetAlias{
					Name:  proto.String(string(form.Name())),
					Value: proto.String(resource.Get(form).String()),
				}
			case form.Message() != nil && form.Name() == "variables":
				target.Variables = stringFields(resource.Get(form).Message(), "")
			case form.Message() != nil:
				given := resource.Get(form).Message()
				text := given.Descriptor().Fields().ByName(form.Name())
				if text != nil && text.Kind() == protoreflect.StringKind {
					target.Alias = &accessv2.TargetAlias{
						Name:  proto.String(string(form.Name())),
						Value: proto.String(given.Get(text).String()),
					}
				}
				target.Variables = stringFields(given, form.Name())
			}
		}
	}
	return append(targets, target)
}

// typeName is the catalog's name of the type of resource a generated
// message is of, or "" for a message that is of none.
func typeName(resource protoreflect.Message) string {
	name, _ := proto.GetExtension(resource.Descriptor().Options(), accessv2.E_CatalogType).(string)
	return name
}

// stringFields is each string field of a message that has a value, by
// name, but for the one named except.
func stringFields(message protoreflect.Message, except protoreflect.Name) map[string]string {
	var fields map[string]string
	message.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Kind() != protoreflect.StringKind || field.IsList() || field.Name() == except {
			return true
		}
		if fields == nil {
			fields = map[string]string{}
		}
		fields[string(field.Name())] = value.String()
		return true
	})
	return fields
}
