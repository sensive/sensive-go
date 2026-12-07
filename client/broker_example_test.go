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

package sensiveclient_test

import (
	"fmt"
	"strings"

	accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
	"google.golang.org/protobuf/proto"
)

// permission is what a permission service of your own is asked about: a
// kind of thing, the one of that kind, and what is done to it. It stands in
// here for whatever model your service already has.
type permission struct {
	Type, Name, Action string
}

// checkFor is the access check for one permission a person asks for. A
// permission that names one HTTP request or gRPC call to one of your
// services is sent as that request. One that Action cannot describe yet
// is sent without one, with the permission's own fields as its details: the
// checker cannot enforce policy on it, so it allows and records it.
func checkFor(email string, p permission) *accessv2.CheckAccessRequest {
	check := &accessv2.CheckAccessRequest{Principal: &accessv2.Principal{Email: proto.String(email)}}
	switch p.Type {
	case "GRPC":
		// A method of one of your own services, named as gRPC names it.
		service, method, _ := strings.Cut(p.Name, "/")
		check.Action = &accessv2.Action{
			Protocol: &accessv2.Action_Grpc{
				Grpc: &accessv2.GrpcRequest{
					Service: proto.String(service),
					Method:  proto.String(method),
				},
			},
		}
	case "HTTP":
		// A route of one of your own services, whose host you know.
		check.Action = &accessv2.Action{
			Protocol: &accessv2.Action_Http{
				Http: &accessv2.HttpRequest{
					Method: proto.String(p.Action),
					Target: &accessv2.HttpRequest_Parts{
						Parts: &accessv2.HttpTarget{
							Host: proto.String("support.acme.internal"),
							Path: proto.String(p.Name),
						},
					},
				},
			},
		}
	default:
		// Anything else, such as a tool an agent calls or access to a whole
		// database: Action has no kind for it yet.
		check.Details = map[string]string{"type": p.Type, "name": p.Name, "action": p.Action}
	}
	return check
}

// A permission service asks about each permission in the shape it has.
func Example_permissionService() {
	for _, p := range []permission{
		{Type: "GRPC", Name: "acme.groups.v1.Groups/ListMembers"},
		{Type: "HTTP", Name: "/cases/export", Action: "POST"},
		{Type: "MCP_TOOL", Name: "get_report_config", Action: "READ"},
		{Type: "DATABASE", Name: "payments/production", Action: "READ"},
	} {
		check := checkFor("jane@acme.com", p)
		switch action := check.GetAction(); {
		case action.GetGrpc() != nil:
			fmt.Println("grpc", action.GetGrpc().GetService(), action.GetGrpc().GetMethod())
		case action.GetHttp() != nil:
			fmt.Println("http", action.GetHttp().GetMethod(), action.GetHttp().GetParts().GetHost(), action.GetHttp().GetParts().GetPath())
		default:
			fmt.Println("no action:", check.GetDetails())
		}
	}
	// Output:
	// grpc acme.groups.v1.Groups ListMembers
	// http POST support.acme.internal /cases/export
	// no action: map[action:READ name:get_report_config type:MCP_TOOL]
	// no action: map[action:READ name:payments/production type:DATABASE]
}
