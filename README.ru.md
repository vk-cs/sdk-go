# VK Cloud SDK GO

[English](README.md) | Русский

> ⚠️ SDK находится в стадии активной разработке и может получать несовместимые изменения.

Воспользуйтесь SDK для удобного взаимодействия с ресурсами VK Cloud изнутри ваших go-приложений.

## Оглавление

- [Возможности](#возможности)
- [Требования](#требования)
- [Установка](#установка)
- [Quick start](#quick-start)
- [Состав SDK](#состав-sdk)
- [Инициализация клиента](#инициализация-клиента)
- [Аутентификация](#аутентификация)
- [Примеры вызовов](#примеры-вызовов)
- [Поддерживаемые версии Go](#поддерживаемые-версии-go)
- [Версионирование и политика совместимости](#версионирование-и-политика-совместимости)
- [Структура репозитория](#структура-репозитория)
- [Поддержка](#поддержка)
- [Лицензия](#лицензия)

## Возможности

- Единообразная модель взаимодействия с ресурсами: `Create` / `Read` / `Update` / `Delete` / `List` / `ListAll` / `Iter` и `<Action>` над ресурсом.
- Поддержаны фильтры и пагинация: задаются объектом `*<Resource>ListParams`.
- Удобная работа с асинхронными операциями: методы возвращают `Operation` для самостоятельного отслеживания выполнения либо позволяют дождаться завершения операции с помощью суффикса .`..AndWait`.
- Аутентификация от имени сервисной учетной записи по токену (рекомендовано) или по логину / паролю.
- Таймауты, ретраи и логирование через `slog` настраиваются на клиенте и переопределяются на отдельный вызов.
- Автоматический `Idempotency-Key` для всех изменяющих запросов.
- Типизированные ошибки API (`*models.CloudAPIError`) с `trace_id` и признаком `retryable`.
- Любой `http.Client` можно подставить в качестве транспорта.

## Требования

- **Go 1.26+** (см. [Поддерживаемые версии Go](#поддерживаемые-версии-go)).
- Доступ к VK Cloud по сети.
- Сервисная учетная запись: токен (рекомендовано) или логин/пароль.

## Установка

SDK для всех сервисов:

```bash
go get github.com/vk-cs/sdk-go/cloudapi@latest
```

SDK для конкретного сервиса:

```bash
go get github.com/vk-cs/sdk-go/services/<service_name>@latest
```

## Quick start

Создадим диск и убедимся, что операция выполнена успешно: op.Status = SUCCESS. Токен берём из переменной окружения `YOUR_TOKEN` (все доступные способы аутентификации описаны в разделе [Аутентификация](#аутентификация)).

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
		Endpoint: new("https://msk.cloud.vk.ru/cloud-api/v1"), // Необязательно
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
	fmt.Printf("Диск создан: id=%s, статус операции=%s\n", op.ResourceID, op.Status)
}
```

## Состав SDK

SDK состоит из нескольких независимо версионируемых Go-модулей:

| Модуль | Путь | Назначение |
|---|---|---|
| `cloudapi` | `github.com/vk-cs/sdk-go/cloudapi` | Агрегатор: один клиент со всеми сервисами. **Рекомендуемая точка входа** |
| `base` | `github.com/vk-cs/sdk-go/base` | Общий HTTP-клиент, опции, аутентификация, ретраи, модели операций и ошибок |
| `services/<сервис>` | `github.com/vk-cs/sdk-go/services/<сервис>` | Модуль отдельного сервиса |

Модули сервисов лежат в каталоге `services/`, по одному на сервис VK Cloud. Набор сервисов растёт: актуальный список смотрите в каталоге [`services/`](services). Для примеров в этом README используются:

| Модуль | Назначение |
|---|---|
| `services/sprut` | Сеть: `Network`, `Subnet`, `Port`, `Router`, `SecurityGroup`, `SecurityGroupRule`, `FloatingIP`, `AnycastIP`, `VPNService` |
| `services/cinder` | Блочные устройства: диски (`Volume`), снапшоты (`Snapshot`), типы дисков (`VolumeType`) |

Если нужен только один сервис, можно подключить его модуль напрямую.

## Инициализация клиента

Все сервисы работают поверх одного `*client.Client`:

```go
c := client.NewClient(opts)
```

`opts` — `*options.Options`, можно передать `nil`: тогда все параметры принимают значения по умолчанию.

Поля `options.Options`:

| Поле | Тип | Описание                                                                                                                                                                                                                                                                                                  |
|---|---|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Endpoint` | `*string` | Базовый URL API, по умолчанию `https://msk.cloud.vk.ru/cloud-api/v1` (`options.DefaultEndpoint`). Завершающий `/` отбрасывается. Читается только при создании клиента                                                                                  |
| `UserAgent` | `*string` | Имя вашего приложения. SDK добавляет после него версии модулей SDK, через которые идёт запрос, и платформу, например `my-app/1.0.0 vkc-sdk-go-base/vX.Y.Z vkc-sdk-go-cloudapi/vX.Y.Z vkc-sdk-go-sprut/vX.Y.Z (goX.Y.Z; linux/amd64)` — это помогает при разборе обращений. Читается только при создании клиента |
| `Auth` | `*options.Authentication` | Способ аутентификации (см. [Аутентификация](#аутентификация))                                                                                                                                                                                                                                             |
| `Timeout` | `*time.Duration` | Таймаут **на один HTTP-запрос**. `0` и меньше — без таймаута. Общее время ожидания `...AndWait` ограничивается контекстом                                                                                                                                                                                 |
| `Retry` | `*options.Retry` | `Attempts` — общее число попыток (включая первую, значение `< 1` считается за `1`), `Delay` — максимальная пауза между попытками (минимальная — `Delay/2`)                                                                                                                                                |
| `Logging` | `*options.Logging` | `Logger` — любой объект с методом `Log(ctx, level, msg, args...)` (подходит `*slog.Logger`), `Level` — уровень записей                                                                                                                                                                                    |
| `Doer` | `base.HTTPClient` | Собственный транспорт с методом `Do(*http.Request)`. По умолчанию `http.DefaultClient`                                                                                                                                                                                                                    |

Пример полной настройки:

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

Ретраи выполняются при сетевых ошибках, ответах `5xx` и `429`. При ошибках аутентификации (`401`/`403`) повтор не делается.

В лог попадают только метод, путь, код ответа и длительность каждого HTTP-запроса (в том числе запросов к сервису аутентификации и повторных попыток). Заголовки и тела запросов и ответов не логируются, поэтому токены и пароли в логи не попадают.

Клиент рассчитан на повторное использование: лучше создать его один раз и передавать дальше, а не создавать на каждый запрос.

### Использование отдельных сервисов

```go
import "github.com/vk-cs/sdk-go/services/sprut"

sprutClient := sprut.New(c) // c — *client.Client
networks, err := sprutClient.Network.List(ctx, nil, nil) // params=nil, opts=nil
```

## Аутентификация

SDK поддерживает два способа. Выбирайте один: если заданы оба, токен, полученный сервисом через пару логин + пароль (способ 2), имеет приоритет над явно переданным токеном (способ 1).

### 1. Готовый токен

Токен передаётся в заголовке `X-Auth-Token`. Подходит, когда токеном управляет внешний код.

```go
opts := &options.Options{
	Auth: &options.Authentication{Token: new("<YOUR_TOKEN>")},
}
```

SDK **не обновляет** такой токен. По истечении срока запросы будут отвечать `UNAUTHENTICATED`, и клиент нужно пересоздать с новым токеном или передавать новый токен в каждый последующий вызов SDK.

### 2. Логин и пароль

Для аутентификации по логину и паролю создайте сервисную учетную запись. Также вам понадобится идентификатор проекта (Project ID) - он доступен в "Настройках проекта" в ЛК. SDK сам получит токен (`POST {KeystoneURL}/v3/auth/tokens`, метод `password`, scope — проект `ProjectID`) и подставит его в каждый запрос. Если `KeystoneURL` не задан, SDK берёт схему и хост из `Endpoint` и добавляет `/infra/identity`.

```go
opts := &options.Options{
	Auth: &options.Authentication{
		Creds: &options.Credentials{
			// Необязательно. Путь /v3/auth/tokens SDK добавляет сам, указывать его не нужно.
			KeystoneURL: "https://msk.cloud.vk.ru/infra/identity",
			Username:    "<YOUR_OS_USERNAME>",
			Password:    "<YOUR_OS_PASSWORD>",
			ProjectID:   "<YOUR_OS_PROJECT_ID>",
			Domain:      "users", // необязательно, по умолчанию "users"
		},
	},
}
```

Поля `Credentials` — обычные строки (в отличие от `Token`, который является указателем).

- Токен кэшируется в памяти процесса на ~59 минут и переиспользуется всеми клиентами с теми же параметрами, поэтому лишних запросов на получение токена не будет.
- Кэш сбрасывается только по истечении времени: если токен был отозван раньше, запросы будут отвечать `UNAUTHENTICATED` до обновления записи.
- Ошибки аутентификации можно проверять через пакет `base/client/decorators`: `decorators.ErrKeystoneAuthForbidden` (`401`/`403` — неверные данные или нет доступа) и `decorators.ErrKeystoneAuthFailed` (прочие сбои).

> **Совет:** не храните пароли и токены в коде и репозитории: используйте [менеджер секретов VK Cloud](https://cloud.vk.ru/docs/security/secret-manager) или другие безопасные хранилища секретов.

## Примеры вызовов

Во всех примерах `api := cloudapi.New(c)`, а последний параметр методов — `opts` (можно передать `nil`). Для ресурсов используется сервис `sprut`, для `<Action>` — `cinder`.

### Модель асинхронных операций

Изменяющие вызовы (`Create`, `Update`, `Delete` и `<Action>`) асинхронные и возвращают `*models.Operation[T]`:

| Метод | Поведение                                                                                                    |
|---|--------------------------------------------------------------------------------------------------------------|
| `Create`, `Update`, `Delete`, `<Action>` | Возвращает операцию сразу, не дожидаясь ее завершения                                                        |
| `CreateAndWait`, `UpdateAndWait`, `DeleteAndWait`, `<Action>AndWait` | Опрашивает `/operations/{id}` с нарастающей паузой (от 1 с, с удвоение до 30 с), пока операция не завершится |
| `Read`, `List`, `ListAll`, `Iter` | Синхронные: ресурс, одна страница, все страницы слайсом, ленивый обход                                       |

`...AndWait` возвращает `nil`-ошибку только при статусе `SUCCESS`. В остальных терминальных статусах (`FAILED`, `CANCELLED`, `PARTIALLY_FAILED`) вернётся и операция, и ошибка, для которой `errors.Is(err, client.ErrOperationFailed)` истинно. Если контекст отменён, вернётся `ctx.Err()`, но уже созданная операция на стороне API продолжит выполняться.

### Создание ресурса

```go
op, err := api.Sprut.Network.Create(ctx, sprut.NetworkCreate{
	Name:        new("backend"),
	Description: new("backend network"),
}, nil)
if err != nil {
	return err
}
fmt.Println(op.OperationID, op.Status) // например, "<id> PENDING"
```

Идентификатор созданного ресурса лежит в `op.ResourceID` (после завершения операции его можно использовать в других запросах). Например, подсеть создаётся в уже готовой сети:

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

> **Совет:** для значений перечислений лучше использовать константы из пакета `generate/generated` соответствующего сервиса.

### Получение ресурса

```go
network, err := api.Sprut.Network.Read(ctx, networkID, nil)
if err != nil {
	return err
}
fmt.Println(*network.Name, *network.Status)
```

Поля ресурсов в основном указатели (`*string`, `*int`, ...): это отличает «не задано» от нулевого значения. Перед разыменованием проверяйте поле на `nil`: в примерах это опущено для краткости.

### Обновление и удаление

`Update` работает как PATCH: поля с типом `nullable.Nullable[T]` позволяют отличить «не менять» от «сбросить в `null`».

```go
_, err := api.Sprut.Network.UpdateAndWait(ctx, networkID, sprut.NetworkUpdate{
	Name:        client.Set("renamed-network"), // новое значение
	Description: client.Null[string](),         // сбросить в null
}, nil)
if err != nil {
	return err
}

_, err = api.Sprut.Network.DeleteAndWait(ctx, networkID, nil)
```

### Список и постраничный обход

`List` возвращает одну страницу. Параметры запроса передаются типизированным объектом `*<Resource>ListParams`, который генерируется из спецификации, `nil` — без параметров.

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

Поля `*ListParams` - указатели: это отличает «не задано» от нулевого значения. Кроме `PageSize` и `PageToken`, в них попадают фильтры ресурса, если API их поддерживает.

`ListAll` собирает все страницы в один срез:

```go
networks, err := api.Sprut.Network.ListAll(ctx, nil, nil)
if err != nil {
	return err
}

for _, n := range networks {
	fmt.Println(*n.Name)
}
```

`Iter` обходит страницы лениво: следующая запрашивается, только когда закончилась текущая, а выход из цикла останавливает обход.

```go
for n, err := range api.Sprut.Network.Iter(ctx, nil, nil) {
	if err != nil {
		return err
	}

	fmt.Println(*n.Name)
}
```

### Ресурс, зависящий от другого ресурса

Правило группы безопасности:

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

### `<Action>` над ресурсом

Кроме CRUD, у ресурсов бывают `<Action>`, например, `POST /<ресурс>/{id}:<Action>`. Пример на сервисе `cinder`:

```go
import "github.com/vk-cs/sdk-go/services/cinder"

// Откат диска к снапшоту
_, err := api.Cinder.Volume.RevertAndWait(ctx, volumeID, cinder.VolumeRevertInput{
	SnapshotId: snapshotUUID,
}, nil)

// <Action> без тела, только чтение: сводка по дискам
summary, err := api.Cinder.Volume.Summary(ctx, nil)
fmt.Println(summary.TotalCount, summary.TotalSize)
```

### Параметры отдельного вызова

Опции клиента можно переопределить для одного вызова: в `opts` у каждого метода есть встроенное поле `*options.Options`. Переопределяются только заданные поля; `Endpoint` и `UserAgent` фиксируются при создании клиента.

```go
_, err := api.Sprut.Network.DeleteAndWait(ctx, networkID, &options.DeleteOptions{
	Options: &options.Options{
		Timeout: new(5 * time.Second),
		Retry:   &options.Retry{Attempts: 5, Delay: time.Second},
	},
})
```

### Идемпотентность

Для `Create`, `Update`, `Delete` и `<Action>` SDK сам генерирует заголовок `Idempotency-Key`. Он создаётся один раз на вызов и **сохраняется между повторными попытками**, так что ретраи не приведут к дублированию ресурса. Если нужно связать повторы на уровне вашего приложения, задайте ключ явно:

```go
key := "order-42-create-network"

op, err := api.Sprut.Network.Create(ctx, body, &options.CreateOptions{
	IdempotencyKey: &key,
})
```

### Работа с операциями напрямую

Если вы запустили операцию без `AndWait`, например в другом процессе, её можно найти и дождаться через базовый клиент:

```go
var op models.Operation[sprut.Network]
err := api.GetClient().GetOperation(ctx, operationID, nil, &op)

op2, err := client.WaitForOperation(ctx, api.GetClient(), &op, nil)
```

Пакеты: `base/client/models` и `base/client`.

### Обработка ошибок

Ошибки API приходят в виде `*models.CloudAPIError`:

```go
_, err := api.Sprut.Network.Read(ctx, networkID, nil)
if apiErr, ok := errors.AsType[*models.CloudAPIError](err); ok {
	switch apiErr.Code {
	case models.CodeNotFound:
		// ресурса нет
	case models.CodeUnauthenticated, models.CodePermissionDenied:
		// проблемы с токеном или правами
	}

	log.Printf("status=%d code=%s trace_id=%s retryable=%t",
		apiErr.Status, apiErr.Code, apiErr.TraceID, apiErr.Retryable)
}
```

- `TraceID` указывайте при обращении в поддержку.
- `Retryable` показывает, имеет ли смысл повторить запрос. `models.IsRetryable(err)` возвращает `true` для любой ошибки, кроме API-ошибки с `Retryable == false`.
- Для провалившейся операции используйте `errors.Is(err, client.ErrOperationFailed)`. Ошибка операции оборачивается в тот же `*models.CloudAPIError`, поэтому `errors.AsType` из примера выше работает и для `...AndWait`. Детали лежат в `op.Error` (`Details` содержит ошибки по полям); для статуса `CANCELLED` поле может быть `nil`, поэтому проверяйте его перед использованием.

## Поддерживаемые версии Go

| Версия Go | Статус |
|---|---|
| 1.26 | Поддерживается. Минимальная версия, указанная в `go.mod`, на ней же работают тесты |
| 1.27 и новее | Ожидается совместимость, но она не проверяется автоматически |
| ниже 1.26 | Не поддерживается: код использует возможности Go 1.26 (`new(expr)`, `errors.AsType`) |

Минимальная версия Go одинакова для всех модулей и записывается в директиве `go` в каждом `go.mod`. Перед обновлением SDK сверяйте её с версией Go в вашем проекте: `go get` может потребовать более новый тулчейн.

## Версионирование и политика совместимости

### Версионирование

SDK использует [семантическое версионирование](https://semver.org/lang/ru/). Каждый модуль версионируется независимо, версия — это git-тег с префиксом пути модуля:

| Модуль | Пример тега |
|---|---|
| `base` | `base/v1.0.0` |
| `services/sprut` | `services/sprut/v1.0.0` |
| `services/cinder` | `services/cinder/v1.0.0` |
| `cloudapi` | `cloudapi/v1.2.0` |

### Как выпускаются версии

Новая версия сервиса выходит при обновлении его OpenAPI-спецификации: код сервиса пересоздаётся, после чего выпускается новая версия `cloudapi`. Версия `cloudapi` зависит от изменения версии сервиса:

| Что произошло | Как меняется `cloudapi` |
|---|---|
| Добавлен новый сервис | растёт MINOR (`v1.2.0` → `v1.3.0`) |
| У сервиса выросла MINOR | растёт MINOR (PATCH сбрасывается) |
| У сервиса выросла PATCH | растёт PATCH |

### Гарантии совместимости

- Типы в пакете сервиса (`sprut.Network`, `cinder.Volume`, `sprut.NetworkListParams`, ...) — псевдонимы типов из `.../generate/generated`. Пакет `generated` является деталью реализации: используйте алиасы из пакета сервиса, а из `generated` берите только константы перечислений.
- Поскольку код генерируется из спецификации API, набор значений перечислений и полей отражает состояние API на момент релиза. Новые значения на стороне API могут появиться раньше, чем выйдет версия SDK.

### Рекомендации по обновлению

1. Фиксируйте версии в `go.mod` (для примеров используется `latest`).
2. Обновление в пределах `v1`:

   ```bash
   go get github.com/vk-cs/sdk-go/cloudapi@latest
   go mod tidy
   ```

3. Чтобы получить свежую версию отдельного сервиса:

   ```bash
   go get github.com/vk-cs/sdk-go/services/<service_name>@latest
   ```

   Go выберет максимальную из запрошенных версий (MVS), так что `cloudapi` продолжит работать с обновлённым сервисом.
4. После обновления запустите тесты и посмотрите `git diff go.mod go.sum`. Версии модулей SDK видны и в заголовке `User-Agent` ваших запросов.
5. Не редактируйте сгенерированные файлы (с заголовком `Code generated ... DO NOT EDIT`): при следующем релизе изменения будут перезаписаны.

## Структура репозитория

```
base/            общий клиент, опции, декораторы (auth, retry, timeout, logging), модели
cloudapi/        агрегатор сервисов
services/<svc>/  модули сервисов
```

## Поддержка

Мы открыты к обращениям через Issues и вкладу через pull requests. В [CONTRIBUTING.md](CONTRIBUTING.md) описаны правила оформления обращений, рассмотрения внешнего вклада, его интеграции во внутреннем репозитории, сохранения авторства и публикации.

Код сервисов и агрегатора генерируется автоматически (файлы с заголовком `Code generated ... DO NOT EDIT`), поэтому изменения в них через pull request приниматься не будут.

Проблемы и вопросы по SDK заводите в [Issues](https://github.com/vk-cs/sdk-go/issues). К обращению приложите версии модулей (из `go.mod` или `User-Agent`) и `trace_id` из ошибки API.

## Лицензия

SDK распространяется под лицензией [Apache License 2.0](LICENSE). Сторонние зависимости и их лицензии перечислены в [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
