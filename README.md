# VK Cloud SDK GO

English | [Русский](README.ru.md)

> ⚠️ SDK is under active development and may make breaking changes.

Use the SDK for convenient interaction with VK Cloud resources from within your Go applications.

## Table of Contents

- [Features](#features)
- [Requirements](#requirements)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [SDK Composition](#sdk-composition)
- [Client Initialization](#client-initialization)
- [Authentication](#authentication)
- [Call Examples](#call-examples)
- [Supported Go Versions](#supported-go-versions)
- [Versioning and Compatibility Policy](#versioning-and-compatibility-policy)
- [Repository Structure](#repository-structure)
- [Support](#support)
- [License](#license)

## Features

- Consistent resource interface: `Create` / `Read` / `Update` / `Delete` / `List` / `ListAll` / `Iter` operations and resource-specific  methods.
- Filtering and pagination support: configured with the `*<Resource>ListParams` object.
- Convenient async operation handling: methods return `Operation` for independent tracking or allow you to wait for completion using the `...AndWait` suffix.
- Service account authentication using a token (recommended) or credentials.
- Timeouts, retries, and logging via `slog` are configured on the client and can be overridden per call.
- Automatic `Idempotency-Key` for all mutating requests.
- Typed API errors (`*models.CloudAPIError`) with `trace_id` and `retryable` indicator.
- Any `http.Client` can be used as a transport.

## Requirements

- **Go 1.26+** (see [Supported Go Versions](#supported-go-versions)).
- Network access to VK Cloud.
- Service account: token (recommended) or username/password.

## Installation

SDK for all services:

```bash
go get github.com/vk-cs/sdk-go/cloudapi@latest
```

SDK for a specific service:

```bash
go get github.com/vk-cs/sdk-go/services/<service_name>@latest
```

## Quick Start

Let's create a disk and make sure that the operation status (op.Status) is SUCCESS. The token is retrieved from the `YOUR_TOKEN` environment variable (all available authentication methods are described in the [Authentication](#authentication) section).

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/vk-cs/sdk-go/base/client"
	"github.com/vk-cs/sdk-go/base/client/options"
	"github.com/vk-cs/sdk-go/cloudapi"
	"github.com/vk-cs/sdk-go/services/cinder"
)

func main() {
	c := client.NewClient(&options.Options{
		Endpoint: new("https://msk.cloud.vk.ru/cloud-api/v1"), // Optional
		Auth:     &options.Authentication{Token: new(os.Getenv("YOUR_TOKEN"))},
		Timeout:  new(30 * time.Second),
	})
	api := cloudapi.New(c)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	op, err := api.Cinder.Volume.CreateAndWait(ctx, cinder.VolumeCreate{
		Name:             new("ssd-20"),
		Size:             new(20),
		VolumeType:       new("ceph-ssd"),
		AvailabilityZone: new("MS1"),
	}, nil)
	if err != nil {
		log.Fatalf("create volume: %v", err)
	}
	fmt.Printf("volume created: id=%s, operation status=%s\n", op.ResourceID, op.Status)
}
```

## SDK Composition

The SDK consists of several independently versioned Go modules:

| Module | Path | Purpose |
|---|---|---|
| `cloudapi` | `github.com/vk-cs/sdk-go/cloudapi` | Aggregator: one client with all services. **Recommended entry point** |
| `base` | `github.com/vk-cs/sdk-go/base` | Common HTTP client, options, authentication, retries, operation and error models |
| `services/<service>` | `github.com/vk-cs/sdk-go/services/<service>` | Individual service module |

Service modules are located in the `services/` directory, one per VK Cloud service. The set of services is growing; see the [`services/`](services) directory for the current list. The examples in this README use:

| Module | Purpose |
|---|---|
| `services/sprut` | Networking: `Network`, `Subnet`, `Port`, `Router`, `SecurityGroup`, `SecurityGroupRule`, `FloatingIP`, `AnycastIP`, `VPNService` |
| `services/cinder` | Block storage: volumes (`Volume`), snapshots (`Snapshot`), volume types (`VolumeType`) |

If you only need one service, you can import its module directly.

## Client Initialization

All services work on top of a single `*client.Client`:

```go
c := client.NewClient(opts)
```

`opts` is `*options.Options` and can be `nil`: all fields then take their default values.

Fields of `options.Options`:

| Field | Type | Description                                                                                                                                                                                                                                                                                           |
|---|---|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Endpoint` | `*string` | Base URL of the API, defaults to `https://msk.cloud.vk.ru/cloud-api/v1` (`options.DefaultEndpoint`). A trailing `/` is stripped. Only read when the client is created                                                                                                                                 |
| `UserAgent` | `*string` | Your application name. The SDK prepends versions of SDK modules used by the request and the platform, e.g., `vkc-sdk-go-base/vX.Y.Z vkc-sdk-go-cloudapi/vX.Y.Z vkc-sdk-go-sprut/vX.Y.Z (goX.Y.Z; linux/amd64) my-app/1.0.0` — this helps with request debugging. Only read when the client is created |
| `Auth` | `*options.Authentication` | Authentication method (see [Authentication](#authentication))                                                                                                                                                                                                                                         |
| `Timeout` | `*time.Duration` | Timeout **per HTTP request**. `0` or less means no timeout. Total waiting time for `...AndWait` is limited by context                                                                                                                                                                                 |
| `Retry` | `*options.Retry` | `Attempts` — total number of attempts (including the first; values < 1 are treated as 1), `Delay` — maximum pause between attempts (minimum is `Delay/2`)                                                                                                                                             |
| `Logging` | `*options.Logging` | `Logger` — any object with method `Log(ctx, level, msg, args...)` (e.g., `*slog.Logger`), `Level` — log level                                                                                                                                                                                         |
| `Doer` | `base.HTTPClient` | Custom transport with method `Do(*http.Request)`. Defaults to `http.DefaultClient`                                                                                                                                                                                                                    |

Example of full configuration:

```go
c := client.NewClient(&options.Options{
	Endpoint:  new("https://msk.cloud.vk.ru/cloud-api/v1"),
	UserAgent: new("my-app/1.0.0"),
	Auth:      &options.Authentication{Token: new("<YOUR_TOKEN>")},
	Timeout:   new(30 * time.Second),
	Retry:     &options.Retry{Attempts: 3, Delay: 2 * time.Second},
	Logging:   &options.Logging{Logger: slog.Default(), Level: slog.LevelDebug},
	Doer:      &http.Client{Transport: myTransport},
})
```

Retries are performed for network errors, `5xx` or `429` responses. Authentication errors (`401`/`403`) are not retried.

Logs contain only the method, path, response code, and duration of each HTTP request (including requests to the authentication service and retry attempts). Request and response headers and bodies are not logged, so tokens and passwords do not appear in logs.

The client is designed for reuse: create it once and pass it around rather than creating a new one for each request.

### Using Individual Services

```go
import "github.com/vk-cs/sdk-go/services/sprut"

sprutClient := sprut.New(c) // c — *client.Client
networks, err := sprutClient.Network.List(ctx, nil, nil) // params=nil, opts=nil
```

## Authentication

The SDK supports two methods. Choose one: if both are set, the token obtained by the service via username + password (method 2) takes precedence over an explicitly passed token (method 1).

### 1. Pre-generated Token

The token is passed in the `X-Auth-Token` header. Suitable when the token is managed by external code.

```go
opts := &options.Options{
	Auth: &options.Authentication{Token: new("<YOUR_TOKEN>")},
}
```

The SDK **does not refresh** such a token. After expiration, requests will return `UNAUTHENTICATED`, and you need to recreate the client with a new token or pass a new token with each subsequent SDK call.

### 2. Username and Password

To authenticate with username and password, create a service account. You will also need the Project ID, which is available in "Project Settings" in the control panel. The SDK will obtain the token itself (`POST {KeystoneURL}/v3/auth/tokens`, `password` method, scope — project `ProjectID`) and use it in every request. If `KeystoneURL` is not set, the SDK takes the scheme and host from `Endpoint` and appends `/infra/identity`.

```go
opts := &options.Options{
	Auth: &options.Authentication{
		Creds: &options.Credentials{
			// Optional. The SDK adds the /v3/auth/tokens path itself, no need to specify it.
			KeystoneURL: "https://msk.cloud.vk.ru/infra/identity",
			Username:    "<YOUR_OS_USERNAME>",
			Password:    "<YOUR_OS_PASSWORD>",
			ProjectID:   "<YOUR_OS_PROJECT_ID>",
			Domain:      "users", // optional, defaults to "users"
		},
	},
}
```

Fields of `Credentials` are regular strings (unlike `Token`, which is a pointer).

- The token is cached in process memory for ~59 minutes and reused by all clients with the same parameters, so there are no unnecessary token requests.
- The cache is cleared only after expiration: if the token is revoked earlier, requests will return `UNAUTHENTICATED` until the cache entry is updated.
- Authentication errors can be checked via the `base/client/decorators` package: `decorators.ErrKeystoneAuthForbidden` (`401`/`403` — invalid credentials or no access) and `decorators.ErrKeystoneAuthFailed` (other failures).

> **Tip:** do not store passwords and tokens in code and repositories: use the [VK Cloud secret manager](https://cloud.vk.ru/docs/security/secret-manager) or other secure secret storage solutions.

## Call Examples

In all examples, `api := cloudapi.New(c)`, and the last parameter of methods is `opts` (can be `nil`). Resources use the `sprut` service, while `<Action>` uses `cinder`.

### Async Operations Model

Mutating calls (`Create`, `Update`, `Delete`, and `<Action>`) are asynchronous and return `*models.Operation[T]`:

| Method | Behavior |
|---|---|
| `Create`, `Update`, `Delete`, `<Action>` | Returns the operation immediately without waiting for completion |
| `CreateAndWait`, `UpdateAndWait`, `DeleteAndWait`, `<Action>AndWait` | Polls `/operations/{id}` with exponential backoff (from 1s, doubling up to 30s) until the operation completes |
| `Read`, `List`, `ListAll`, `Iter` | Synchronous: resource, one page, all pages as a slice, lazy iteration |

`...AndWait` returns a `nil` error only on `SUCCESS` status. For other terminal statuses (`FAILED`, `CANCELLED`, `PARTIALLY_FAILED`), both the operation and an error are returned, for which `errors.Is(err, client.ErrOperationFailed)` is true. If the context is cancelled, `ctx.Err()` is returned, but the already-created operation on the API side continues to execute.

### Creating a Resource

```go
op, err := api.Sprut.Network.Create(ctx, sprut.NetworkCreate{
	Name:        new("backend"),
	Description: new("backend network"),
}, nil)
if err != nil {
	return err
}
fmt.Println(op.OperationID, op.Status) // e.g., "<id> PENDING"
```

The ID of the created resource is in `op.ResourceID` (after the operation completes, it can be used in other requests). For example, a subnet is created in an already-ready network:

```go
netOp, err := api.Sprut.Network.CreateAndWait(ctx, sprut.NetworkCreate{
	Name: new("backend"),
}, nil)
if err != nil {
	return err
}

subnetOp, err := api.Sprut.Subnet.CreateAndWait(ctx, sprut.SubnetCreate{
	Name:      new("backend-subnet"),
	NetworkId: netOp.ResourceID,
	IpVersion: 4,
	Cidr:      new("10.0.0.0/24"),
}, nil)
```

> **Tip:** for enum values, it's better to use constants from the `generate/generated` package of the corresponding service.

### Reading a Resource

```go
network, err := api.Sprut.Network.Read(ctx, networkID, nil)
if err != nil {
	return err
}
fmt.Println(*network.Name, *network.Status)
```

Resource fields are mostly pointers (`*string`, `*int`, ...): this distinguishes "not set" from zero values. Check the field for `nil` before dereferencing: in examples this is omitted for brevity.

### Update and Delete

`Update` works like PATCH: fields with type `nullable.Nullable[T]` allow you to distinguish "don't change" from "reset to `null`".

```go
_, err := api.Sprut.Network.UpdateAndWait(ctx, networkID, sprut.NetworkUpdate{
	Name:        client.Set("renamed-network"), // new value
	Description: client.Null[string](),         // reset to null
}, nil)
if err != nil {
	return err
}

_, err = api.Sprut.Network.DeleteAndWait(ctx, networkID, nil)
```

### List and Pagination

`List` returns one page. Query parameters are passed using a typed `*<Resource>ListParams` object generated from the specification, `nil` means no parameters.

```go
page, err := api.Sprut.Network.List(ctx, &sprut.NetworkListParams{
	PageSize: new(100),
}, nil)
if err != nil {
	return err
}

for _, n := range page.Items {
	fmt.Println(*n.Name)
}
```

Fields of `*ListParams` are pointers: this distinguishes "not set" from zero values. Besides `PageSize` and `PageToken`, filters are included if the API supports them.

`ListAll` collects all pages into a single slice:

```go
networks, err := api.Sprut.Network.ListAll(ctx, nil, nil)
if err != nil {
	return err
}

for _, n := range networks {
	fmt.Println(*n.Name)
}
```

`Iter` iterates through pages lazily: the next page is requested only when the current one is exhausted, and exiting the loop stops the iteration.

```go
for n, err := range api.Sprut.Network.Iter(ctx, nil, nil) {
	if err != nil {
		return err
	}

	fmt.Println(*n.Name)
}
```

### Resource Dependent on Another Resource

Security group rule:

```go
_, err := api.Sprut.SecurityGroupRule.CreateAndWait(ctx, sprut.SecurityGroupRuleCreate{
	SecurityGroupId: sgID,
	Direction:       "ingress",
	Protocol:        new("tcp"),
	PortRangeMin:    new(443),
	PortRangeMax:    new(443),
	RemoteIpPrefix:  new("0.0.0.0/0"),
}, nil)
```

### `<Action>` on a Resource

Besides CRUD, resources can have `<Action>`, for example, `POST /<resource>/{id}:<Action>`. Example on the `cinder` service:

```go
import "github.com/vk-cs/sdk-go/services/cinder"

// Revert volume to snapshot
_, err := api.Cinder.Volume.RevertAndWait(ctx, volumeID, cinder.VolumeRevertInput{
	SnapshotId: snapshotUUID,
}, nil)

// <Action> without body, read-only: volume summary
summary, err := api.Cinder.Volume.Summary(ctx, nil)
fmt.Println(summary.TotalCount, summary.TotalSize)
```

### Per-Call Options

Client options can be overridden for a single call: each method has a built-in `*options.Options` field in `opts`. Only the specified fields are overridden; `Endpoint` and `UserAgent` are fixed when the client is created.

```go
_, err := api.Sprut.Network.DeleteAndWait(ctx, networkID, &options.DeleteOptions{
	Options: &options.Options{
		Timeout: new(5 * time.Second),
		Retry:   &options.Retry{Attempts: 5, Delay: time.Second},
	},
})
```

### Idempotency

For `Create`, `Update`, `Delete`, and `<Action>`, the SDK automatically generates an `Idempotency-Key` header. It is created once per call and **preserved across retries**, so retries will not lead to resource duplication. If you need to link retries at your application level, set the key explicitly:

```go
key := "order-42-create-network"

op, err := api.Sprut.Network.Create(ctx, body, &options.CreateOptions{
	IdempotencyKey: &key,
})
```

### Working with Operations Directly

If you started an operation without `AndWait`, for example in another process, you can find and wait for it via the base client:

```go
var op models.Operation[sprut.Network]
err := api.GetClient().GetOperation(ctx, operationID, nil, &op)

op2, err := client.WaitForOperation(ctx, api.GetClient(), &op, nil)
```

Packages: `base/client/models` and `base/client`.

### Error Handling

API errors come as `*models.CloudAPIError`:

```go
_, err := api.Sprut.Network.Read(ctx, networkID, nil)
if apiErr, ok := errors.AsType[*models.CloudAPIError](err); ok {
	switch apiErr.Code {
	case models.CodeNotFound:
		// resource not found
	case models.CodeUnauthenticated, models.CodePermissionDenied:
		// token or permission issues
	}

	log.Printf("status=%d code=%s trace_id=%s retryable=%t",
		apiErr.Status, apiErr.Code, apiErr.TraceID, apiErr.Retryable)
}
```

- Provide `TraceID` when contacting support.
- `Retryable` indicates whether it makes sense to retry the request. `models.IsRetryable(err)` returns `true` for any error except an API error with `Retryable == false`.
- For a failed operation, use `errors.Is(err, client.ErrOperationFailed)`. Operation errors are wrapped in the same `*models.CloudAPIError`, so `errors.AsType` from the example above works for `...AndWait` as well. Details are in `op.Error` (`Details` contains field-specific errors); for `CANCELLED` status, the field may be `nil`, so check it before use.

## Supported Go Versions

| Go Version | Status |
|---|---|
| 1.26 | Supported. Minimum version specified in `go.mod`, tests run on it |
| 1.27 and newer | Expected to be compatible, but not tested automatically |
| Below 1.26 | Not supported: code uses Go 1.26 features (`new(expr)`, `errors.AsType`) |

The minimum Go version is the same for all modules and is recorded in the `go` directive in each `go.mod`. Before updating the SDK, verify it matches your project's Go version: `go get` may require a newer toolchain.

## Versioning and Compatibility Policy

### Versioning

The SDK uses [semantic versioning](https://semver.org/). Each module is versioned independently; the version is a git tag with the module path prefix:

| Module | Example Tag |
|---|---|
| `base` | `base/v1.0.0` |
| `services/sprut` | `services/sprut/v1.0.0` |
| `services/cinder` | `services/cinder/v1.0.0` |
| `cloudapi` | `cloudapi/v1.2.0` |

### How Versions Are Released

A new service version is released when its OpenAPI specification is updated: the service code is regenerated, after which a new `cloudapi` version is released. The `cloudapi` version depends on the service version change:

| What Happened | How `cloudapi` Changes |
|---|---|
| New service added | MINOR grows (`v1.2.0` → `v1.3.0`) |
| Service MINOR increased | MINOR grows (PATCH resets) |
| Service PATCH increased | PATCH grows |

### Compatibility Guarantees

- Types in the service package (`sprut.Network`, `cinder.Volume`, `sprut.NetworkListParams`, ...) are type aliases from `.../generate/generated`. The `generated` package is an implementation detail: use aliases from the service package, and take enum constants only from `generated`.
- Since the code is generated from the API specification, the set of enum values and fields reflects the state of the API at release time. New values on the API side may appear before an SDK version is released.

### Update Recommendations

1. Pin versions in `go.mod` (examples use `latest`).
2. Updating within `v1`:

   ```bash
   go get github.com/vk-cs/sdk-go/cloudapi@latest
   go mod tidy
   ```

3. To get a fresh version of an individual service:

   ```bash
   go get github.com/vk-cs/sdk-go/services/<service_name>@latest
   ```

   Go will select the maximum of the requested versions (MVS), so `cloudapi` continues to work with the updated service.

4. After updating, run tests and check `git diff go.mod go.sum`. SDK module versions are also visible in the `User-Agent` header of your requests.

5. Do not edit generated files (with the header `Code generated ... DO NOT EDIT`): they will be overwritten on the next release.

## Repository Structure

```
base/            common client, options, decorators (auth, retry, timeout, logging), models
cloudapi/        service aggregator
services/<svc>/  service modules
```

## Support

We welcome issues and pull requests. See [CONTRIBUTING.md](CONTRIBUTING.md) for reporting guidelines and how external contributions are reviewed, integrated internally, credited, and published.

Service and aggregator code is generated automatically (files with header `Code generated ... DO NOT EDIT`), so changes to them via pull request will not be accepted.

Report problems and questions about the SDK in [Issues](https://github.com/vk-cs/sdk-go/issues). Include SDK module versions (from `go.mod` or `User-Agent`) and the `trace_id` from the API error.

## License

The SDK is distributed under the [Apache License 2.0](LICENSE). Third-party dependencies and their licenses are listed in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
