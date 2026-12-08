# sensive-go/grpc

Sensive access control for Go gRPC services, imported as `sensivegrpc`.

Sensive uses your organization's access policies to decide whether a
person or AI agent inside your organization may perform an operation. You
describe what each method does with data as protobuf options in your
service's own `.proto` files. The server interceptors in this module read
those options on every call, recognize who is calling, ask the Dynamic
Access Checker, and let the call through or refuse it.

```bash
go get github.com/sensive/sensive-go/grpc
go get github.com/sensive/sensive-go/identity/aws   # the platform the service runs on
```

```go
import (
    sensivegrpc "github.com/sensive/sensive-go/grpc"
    // The service's identity on its platform: here AWS.
    sensiveaws "github.com/sensive/sensive-go/identity/aws"
    // The check's types: the Principal your resolver returns.
    accessv2 "github.com/sensive/sensive-go/client/gen/sensive/access/v2"
)
```

## How it works

- **Only annotated methods are gated.** A method with a Sensive `operation`
  option is checked; any other method, health checks and reflection
  included, is never touched.
- **Only your employees and internal AI agents are checked.** A function
  you write, the principal resolver, looks at each call and returns the
  employee or agent behind it, or `nil`. A call with neither, such as one
  from your product's own users or from another service, passes untouched
  and Sensive is never contacted.
- **A check carries the call as it arrived.** The service and the method,
  the authority, the metadata without its credentials, and a unary call's
  request message. You write no code to say which customer or record a
  call touches: that is in the message the check carries.
- **Two tokens travel as metadata.** A caller who has justified their
  access sends a context token in `sensive-context-token`. A
  response the checker decided carries its signed decision token in
  `sensive-decision-token`, allowed or denied.
- **The mode decides what a decision does.** In `ENFORCED` mode the
  checker's decision stands. In `LOG_ONLY` mode every call proceeds and the
  checker records what it would have decided. In `DISABLED` mode nothing
  is checked.

## 1. Describe your methods

Import the Sensive options, declare the application once per service, and
put an `operation` on each method:

```protobuf
syntax = "proto3";

package acme.ledger.v1;

import "sensive/v1/annotations.proto";

option go_package = "example.com/ledger/acme/ledger/v1;ledgerpb";

service Transactions {
  option (sensive.v1.application) = {
    name: "ledger"
    categories: ["financial"]
  };

  rpc ListTransactions(ListTransactionsRequest) returns (ListTransactionsResponse) {
    option (sensive.v1.operation) = {
      capability: {
        sources: [APPLICATION_USER]
        semantic_roles: [CORE_CONTENT]
        action_types: [LIST]
      }
      usage: {
        subjects: [USER]
        source_details: [USER]
      }
    };
  }
}

message ListTransactionsRequest {
  string account_id = 1;
}
```

- `application` is your application's `name`, one spelling per
  application, and its `categories`: broad labels for the kind of thing it
  is, such as `financial` or `infrastructure`. `default_application` on
  the file applies to every service in it that declares none.
- `capability` is what the data is and what the method does with it, true
  of your application whoever uses it:
  - `sources`: where the data comes from.
  - `semantic_roles`: the nature of the data.
  - `action_types`: the method's effect: create, read, update, delete or
    list.
- `usage` is how your organization uses the method. Optional:
  - `subjects`: who the data is about.
  - `source_details`: who produced the data, when it comes from your
    application's users.

Every value is defined by its comment in
`proto/sensive/taxonomy/v1/taxonomy.proto`, and every option and rule in
`proto/sensive/v1/annotations.proto`.

**Compiling.** Put this module's `proto/` directory on your proto import
path, and generate Go code for your own protos only. The Sensive protos'
Go bindings ship in these modules and the protos name them in their
`go_package`, so your generated code imports them as they are; generating
them a second time registers the same files twice, which panics at
startup. With `protoc`:

```sh
protoc -I . -I "$(go list -m -f '{{.Dir}}' github.com/sensive/sensive-go/grpc)/proto" \
  --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  acme/ledger/v1/ledger.proto
```

With `buf`, the directory has to be inside your workspace: copy it in,
list it as a module in `buf.yaml`, and generate with `--path` naming your
own protos. If your `buf.gen.yaml` sets a managed-mode `go_package_prefix`,
scope it to your own protos with `path:` so it leaves the Sensive files
alone.

## 2. Recognize who is calling

```go
func principal(_ context.Context, md metadata.MD, _ string) *accessv2.Principal {
    if v := md.Get("x-workforce-user"); len(v) > 0 && v[0] != "" { // set only by a trusted hop
        return &accessv2.Principal{Email: proto.String(v[0])}
    }
    return nil
}
```

The resolver returns the check's principal: the employee's or agent's
`Email`, and the `Issuer` and `Claims` of the credential your service
verified. Send whichever you have.

The resolver runs on every call, so it stays synchronous and does no I/O.
Return a principal only when a verified source positively identifies one,
never because a field is missing. A call the resolver does not recognize
is not checked, so internal traffic has to carry a signal your
infrastructure sets and outside callers cannot. A resolver that panics is
treated as returning `nil`.

## 3. Install the interceptors

```go
gate, err := sensivegrpc.FromEnv(sensiveaws.Identity(), principal)
if err != nil {
    log.Fatal(err)
}
defer gate.Close()

server := grpc.NewServer(
    grpc.ChainUnaryInterceptor(authenticate, gate.Unary()),
    grpc.ChainStreamInterceptor(authenticateStream, gate.Stream()),
)
ledgerpb.RegisterTransactionsServer(server, &transactions{})

if err := gate.Verify(server); err != nil {
    log.Fatal(err)
}
```

- **The first argument is the service's identity**, which the checks
  carry: here the AWS role it runs as, from
  `github.com/sensive/sensive-go/identity/aws`. Step 4 says which to
  pass.
- **Chain the interceptors after your authentication**, so the resolver
  sees an authenticated call.
- **`Verify`** runs once, after every service is registered and before
  `Serve`. It checks every annotation. It returns every problem, joined,
  and logs one line of coverage naming the methods that are not gated:
  `sensive_coverage gated=N ungated=M ungated_methods=[...]`.
- **Options say what a check leaves out.** By default it carries every
  metadata key but `authorization`, `proxy-authorization`, `cookie` and
  the context token. `sensivegrpc.WithoutMetadata("x-api-key")` leaves
  out any other key that carries a secret in your service, and with no
  key named, all of the metadata. `sensivegrpc.WithoutBody()` leaves out
  the request message, which is also left out when it is over 32 KiB.
- **`Close`**, once the server has stopped, closes the client the
  interceptors built, first sending the `LOG_ONLY` checks still in flight.
- **`New(cfg, opts...)`** builds the interceptors from a `Config`: the
  resolver, a `Logger` (default `slog.Default()`), and the `Checker` they
  ask, which is required: a client `sensiveclient.FromEnv` built, with dial
  options of its own or shared with other code, or a stand-in for tests. A
  `Checker` you pass is yours to close.

`sensiveclient` is `github.com/sensive/sensive-go/client`. A service imports
it only for what this page names from it: a `Checker` of its own, an
identity other than one platform's, and the error `FromEnv` returns.

## 4. Configure the deployment

The client reads its settings from the environment, and only from it:

| Variable | What it is | Default |
|---|---|---|
| `SENSIVE_DAC_URL` | The Dynamic Access Checker's URL | Required |
| `SENSIVE_ENVIRONMENT` | `PRODUCTION_DATA` or `TEST_DATA`: whether this deployment serves real data | `PRODUCTION_DATA` |
| `SENSIVE_TIMEOUT_MS` | How long one check may take, in milliseconds | `5000` |
| `SENSIVE_MODE` | `ENFORCED`, `LOG_ONLY` or `DISABLED` | `ENFORCED` |
| `SENSIVE_SERVICE_IDENTITY_SOURCE` | Where the service's identity comes from: `file:<path>`, `none`, or one of the platforms the service passes to `FromEnv`, such as `aws` | Detected |

Values are trimmed, an empty value counts as unset, and a value from a
list is spelled exactly as shown. In `DISABLED` mode no other variable is
read. `FromEnv` returns a `*sensiveclient.ConfigError` naming any variable it
cannot read, and logs once what it read.

Every check carries a token the service's own platform signs for it, so
the deployment knows which service is asking. Pass `FromEnv` the identity
of the platform the service runs on: `sensiveaws.Identity()` from
`github.com/sensive/sensive-go/identity/aws`, `sensivegcp.Identity()`
from `.../identity/gcp`, both in `sensiveclient.Detect(...)` for a service
that runs on either, or `sensiveclient.NoIdentity()` on Kubernetes, where
you mount a projected token for the checker. The client's README says
[where the token comes from](../client/README.md#your-services-identity)
and how the deployment admits the service.

To introduce Sensive to a running service, start in `LOG_ONLY` mode: every
call proceeds without waiting on the checker, and the access log shows
what your policies would have decided. Switch to `ENFORCED` once they
decide as you intend.

## What callers see

| Case | The call | Decision token |
|---|---|---|
| Allowed | The handler runs | In the response header metadata, in `ENFORCED` mode |
| Denied by policy | Fails with `PermissionDenied`, reason `ACCESS_DENIED` | In the response header metadata and the error |
| The checker cannot be reached, times out or fails | Fails with `PermissionDenied`, reason `CHECKER_UNAVAILABLE` | None |
| An invalid annotation | Fails with `PermissionDenied`, reason `MISCONFIGURED` | None |

The last two deny in `ENFORCED` mode only; in `LOG_ONLY` and `DISABLED`
mode the call proceeds. A call with no principal always proceeds, even to a
method whose annotation is invalid.

A denial's status carries an `errdetails.ErrorInfo` in the domain
`sensive.ai` with the reason and, for `ACCESS_DENIED`, the decision token,
so the token survives a chain of callers. `sensivegrpc.Denial(err)` reads
them back:

```go
if reason, token, ok := sensivegrpc.Denial(err); ok {
    // reason is one of the sensivegrpc.Reason* constants.
}
```

Streams are checked once, when they open, before any message, so a
stream's check carries no request message.

## Behind a gateway

Anything in front of the service must pass the two tokens' headers
unchanged. Envoy, Connect and gRPC-Web do. grpc-gateway renames headers by
default, so wrap its two header matchers where the mux is built:

```go
mux := runtime.NewServeMux(
    runtime.WithIncomingHeaderMatcher(sensivegrpc.IncomingHeaderMatcher(runtime.DefaultHeaderMatcher)),
    runtime.WithOutgoingHeaderMatcher(sensivegrpc.OutgoingHeaderMatcher(runtime.DefaultHeaderMatcher)),
)
```

Each passes its token through and leaves every other header to the
matcher it wraps; if the mux already sets one, wrap that one instead. A
denial needs nothing more: grpc-gateway's default error handler answers
`PermissionDenied` with 403 and forwards the decision token. This module
does not depend on grpc-gateway; the wrappers are plain functions of the
shape it takes.

## Calling other services

Sensive checks at the service a person calls, and the calls that service
makes in turn run under its own authority, so they need nothing. Only a
connection that forwards the caller's identity to a service that checks
it too takes the client interceptors, so the context token travels with
the identity:

```go
conn, err := grpc.NewClient(target,
    grpc.WithUnaryInterceptor(sensivegrpc.UnaryClient()),
    grpc.WithStreamInterceptor(sensivegrpc.StreamClient()))
```

## Testing

Run tests with `SENSIVE_MODE=DISABLED` and every call reaches its handler
with no checker. To test the gating itself, pass a stand-in as
`Config.Checker`: anything with the `sensiveclient.AccessChecker` methods,
`CheckAccess` returning the `sensiveclient.Result` you want and `Failed` returning
the result for a check that could not be built.

## What the module contains

`proto/` holds the Sensive options (`sensive/v1/annotations.proto`) and the
taxonomy they use, which your protos compile against. `gen/` holds the
options' Go bindings, generated from `proto/`. The module's own tests, run
with `go test ./...`, read the cases in `testdata/`.

## License

Apache-2.0: see [LICENSE](../LICENSE).
