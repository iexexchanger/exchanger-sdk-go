# Быстрый старт с Go SDK

1. Подключите модуль `github.com/iexexchanger/exchanger-sdk-go`. При локальной разработке добавьте `replace` на путь к checkout в потребляющем `go.mod`.
2. Создайте клиент через `exchanger.New`. Передайте origin обменника, Bearer-токен и секрет HMAC из одного API-ключа.
3. Проверьте `Platform().Ping(ctx)` и `Platform().PrivatePing(ctx)`. Возвращённые идентификаторы запроса доступны в `Metadata`.
4. Вызовите `Exchange().Quote`, передайте snapshot и поля заявки в `Orders().Preflight`. Если сервер разрешил создание, сохраните ключ операции и результат `OrderRequest.JSON()` перед вызовом `Orders().CreateRaw`.
5. Проверяйте факт оплаты через `Orders().PaymentStatus`. Для проверки входящего вебхука используйте `webhooks.NewVerifier` с секретом подписки и сырым телом HTTP-запроса.

[Пример обмена и команды проверки](../README.md)
