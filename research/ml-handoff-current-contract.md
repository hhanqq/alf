# Текущий ML-контракт: аудит реализации

Проверено по локальным исходникам 23.10.2026. Это описание существующего прототипа для передачи ML-специалисту, **не утверждённая целевая архитектура**. Код не менялся; сервисы в рамках аудита не запускались. Ссылки ведут на сохраняемый read-only снимок `research/ml-handoff/reference/`; исходные пути — те же относительно `prototype/alf/`.

## 1. Граница ответственности

Backend уже реализует сбор RSS и данных ЦБ, построение профиля компании, вызовы отдельного сервиса embeddings, префильтр новостей, объединение в сюжеты, объяснимый scoring по компании и роли, ленту, поиск, кэш разборов и журналирование. ML-специалисту не требуется заново писать эти компоненты ради подключения модели. Текущие задачи ML: разметка одной новости, сбор персонального разбора через доступные инструменты, ответы на уточнения. Разделение описано в [README: «Кто за что отвечает»](ml-handoff/reference/README.md#L125) и подтверждается [collector](ml-handoff/reference/internal/collector/collector.go#L1), [Pipeline.RunOnce/process](ml-handoff/reference/internal/pipeline/pipeline.go#L89), [assignStory](ml-handoff/reference/internal/pipeline/pipeline.go#L252), [scoring.Score](ml-handoff/reference/internal/scoring/scoring.go#L54), [profile.Features/Builder](ml-handoff/reference/internal/profile/profile.go#L22).

ML получает корпоративные данные через Tool API; прямой доступ к БД не входит в действующий контракт. Распознавание PDF в `chunks.json` упомянуто в README как отдельная ML-задача, но **не является одним из HTTP endpoints `/v1/*`**, проверенных ниже.

## 2. Реальные ML endpoints и транспорт

Маршруты реально зарегистрированы в [cmd/mlstub/main.go](ml-handoff/reference/cmd/mlstub/main.go#L26); типы — [internal/mlapi/mlapi.go](ml-handoff/reference/internal/mlapi/mlapi.go#L17), клиент backend — [client.go](ml-handoff/reference/internal/mlapi/client.go#L22). Порт заглушки по умолчанию `8090`, адрес ML настраивается через `ML_URL`.

| Метод | Запрос backend → ML | Успешный ответ ML → backend | Ограничение времени |
|---|---|---|---|
| `GET /health` | Без тела | HTTP 200; заглушка отдаёт текст `ok` | Healthcheck 3 с по README |
| `POST /v1/enrich` | JSON `EnrichRequest` | JSON `Enrichment` | 2 мин в ML-клиенте |
| `POST /v1/insight` | JSON `InsightRequest` | HTTP 200, `text/event-stream`: `step`, затем итоговый `insight`; при ошибке `error` | 5 мин на запуск в backend |
| `POST /v1/chat` | JSON `ChatRequest` | JSON `ChatResponse` | 3 мин в ML-клиенте |

Backend отправляет `Content-Type: application/json` и принимает **только HTTP 200**; 201/202/204 также станут ошибкой. Для `/v1/insight` нужен SSE, а не один JSON-ответ: `event: step` / `data: {Step}`, итог `event: insight` / `data: {Insight}`, ошибка `event: error` / `data: {"message":"…"}`. Каждое событие завершается пустой строкой. Клиент возвращает первый итоговый `insight`; EOF без него — ошибка. Нераспознанные события игнорируются, ошибочный JSON шага пропускается. Максимальный токен сканера — 4 MiB; практический совместимый вариант — один JSON в одной строке `data:`. Автоматического retry/resume SSE в клиенте нет. См. [Client.Insight/post](ml-handoff/reference/internal/mlapi/client.go#L43), [таймаут запуска](ml-handoff/reference/internal/api/insights.go#L76).

Не путать потоки: публичный backend endpoint `/api/stories/{id}/insight` отдаёт UI события `run`, `step`, `done`, `error`; ML должен отдавать именно `step`, `insight`, `error`. Backend сам сохраняет результат и формирует `done`. [OpenAPI](ml-handoff/reference/contracts/openapi.yaml#L83) описывает backend и Tool API, **не содержит схем запросов ML `/v1/*`**.

## 3. Поля запросов и ответов

### Запросы

Ниже перечислены поля, которые сериализует действующий Go-клиент. Отдельной JSON Schema запросов с `required` нет. Заглушка проверяет успешность JSON-декодирования, но не полноту полей: пропущенные значения превращаются в нули/пустые строки. Поэтому отсутствие ошибки заглушки не доказывает правильность запроса.

| Структура | Поля текущего сообщения |
|---|---|
| `EnrichRequest` | `news`: `{id:int64, title:string, source:string, published_at:date-time}`; `summary` и `body` могут отсутствовать, если пусты. В pipeline `source` заполняется идентификатором источника (`source_id`), а не обязательно отображаемым названием СМИ. Полного текста может не быть. |
| `InsightRequest` | `run_id:int64`, `company_id:string`, `user_role:string`, `story_id:int64`, `news_id:int64`, `tools:{base_url:string,token:string}`. Сама новость и профиль не вложены: их получают инструментами. |
| `ChatRequest` | `run_id`, `company_id`, `user_role`, `insight:Insight`, `news_id`, `question:string`, `history:[{role,content}]`, `tools`. `story_id` отдельно не передаётся. |
| `Step` | `seq:int`, `kind:string`, `title:string`; `detail:string` опционален. Предусмотренные значения `kind`: `plan`, `tool`, `llm`, `check`, `final`. |

См. [NewsItem/EnrichRequest](ml-handoff/reference/internal/mlapi/mlapi.go#L17), [InsightRequest/Step](ml-handoff/reference/internal/mlapi/mlapi.go#L53), [ChatRequest](ml-handoff/reference/internal/mlapi/mlapi.go#L115), [pipeline.claim](ml-handoff/reference/internal/pipeline/pipeline.go#L183). Backend не пропускает пустой вопрос и ограничивает входное тело чата 64 KiB; история — последние 20 входных сообщений, из них только `user`/`assistant`, до 2000 символов в каждой реплике. Это фильтрация backend, а не обработка истории заглушкой. [chat](ml-handoff/reference/internal/api/insights.go#L324), [sanitizeHistory](ml-handoff/reference/internal/api/insights.go#L555).

### Ответ разметки `Enrichment`

По [enrichment.schema.json](ml-handoff/reference/contracts/enrichment.schema.json#L6) **обязательны все 13 полей**: `relevant:boolean`, `event_type`, `factors`, `okved_sections`, `okved_divisions`, `countries`, `currencies`, `commodities`, `entities`, `key_facts`, `importance:number[0..1]`, `model:string`, `prompt_version:string`. Списки передавать массивами, при отсутствии данных — `[]`.

- `event_type`: `monetary_policy`, `fx`, `prices`, `commodity_prices`, `regulation`, `tax`, `trade`, `tariffs`, `demand`, `industry`, `corporate`, `budget`, `labor`, `markets`, `other`. Комментарий к Go-полю перечисляет меньше значений; схема включает `prices` и `markets`, заглушка их использует.
- `factors`: упорядоченные по значимости значения `key_rate`, `fx`, `inflation`, `consumer_demand`, `construction`, `real_estate`, `oil_fuel`, `metals`, `agro_food`, `energy`, `logistics`, `trade_sanctions`, `tax_regulation`, `labor_market`, `budget_gov`, `finance`. Порядок влияет на существующий scoring: веса позиций 1; 0,7; 0,4.
- `okved_sections`: строки `A`–`U`; `okved_divisions`: целые 1–99; страны — в написании данных ФТС (например, `КИТАЙ`), валюты — три заглавные латинские буквы. `entities` — `{name,type}`, оба обязательны; типы `company/regulator/government/country/person/commodity/index`. `key_facts` — подтверждённые текстом факты без выводов.

### Итоговый разбор `Insight` и ответ `ChatResponse`

По [insight.schema.json](ml-handoff/reference/contracts/insight.schema.json#L6) обязательны `headline`, шесть массивов утверждений `what_happened`, `why_it_matters`, `risks`, `opportunities`, `actions`, `bank_view`, а также `confidence:number[0..1]`, `limitations:string[]`, `model`, `prompt_version`. Для самих блоков нет `minItems`: схема допускает пустые массивы. Нет проверки непустого текста заголовка/утверждения.

Каждый `Claim` требует `text:string`, `kind:fact|alfa_analytics|model`, `sources:string[]` минимум с одним элементом формата `news:…`, `chunk:…`, `forecast:…`, `market:…`, `counterparty:…`, `feature:…`. Это значения `ref` из Tool API, не свободные URL. `product` опционален; перечисление банковских продуктов в описании — **не enum и не runtime-ограничение**. Для `bank_view` описание требует `kind=alfa_analytics`, но схема использует общий тип Claim и это требование **структурно не принуждает**. [Claim](ml-handoff/reference/internal/mlapi/mlapi.go#L79).

По [chat.schema.json](ml-handoff/reference/contracts/chat.schema.json#L6) обязательны `answer:string`, `claims:Claim[]`, `suggested_questions:string[]`. Чат отвечает обычным JSON, не SSE. `confidence` — числовое поле контракта; доказательств статистической калибровки или трактовки как вероятности правильности нет.

## 4. Доступные tool-calls

ML использует переданные `tools.base_url` и `Authorization: Bearer <tools.token>`. В текущей поставке базовый путь — `/internal/tools`, отдельный внутренний порт `8079`. Токен подписан backend, относится к `run_id`, валиден для запуска не старше часа; компания/роль берутся из записи запуска. Частные профиль и контрагенты ограничены этой компанией; новости, аналитика и рынок — общий корпус. Нельзя заменять run-token на пользовательскую cookie. [ToolsAccess](ml-handoff/reference/internal/mlapi/mlapi.go#L53), [регистрация и toolRun](ml-handoff/reference/internal/api/tools.go#L34).

| Относительный путь | Параметры и фактические границы | Ответ |
|---|---|---|
| `GET /news` | Без ID; новость текущего запуска | `ToolNews`: `ref,id,title,source,url,published_at`; опционально summary/body/enrichment/score |
| `GET /company_profile` | Профиль компании запуска | `ToolProfile`: `ref,company_id,text,features`; `features` — структура backend `profile.Features` |
| `GET /relevance` | Связь текущих компании, роли и сюжета | `ToolRelevance`: `score,components,matched,reasons`; у matched — фактор, вес, объяснения, ref |
| `GET /counterparties` | `direction=suppliers\|customers`; по умолчанию suppliers, в реализации любое значение кроме customers также даёт suppliers; limit по умолчанию/максимум 5 | `ToolCounterparty[]`: ref, ID, отрасль/регион при наличии, amount_rub, share; внутренние переводы исключены профилированием |
| `GET /search_news` | `q`; days 14 по умолчанию, максимум 90; limit 5/20. Пустой q фактически возвращает `[]` | Семантический поиск по размеченным деловым новостям; `ToolNews[]` с score, обычно заголовок/лид без body/enrichment |
| `GET /search_analytics` | `q`, опциональный factor; limit 3/10. Пустой q → `[]`; неизвестный factor → 400 | `ToolChunk[]`: ref,doc_id,doc_title,published_on,stale,page,content,score |
| `GET /bank_forecasts` | Опциональный indicator; без него все доступные прогнозы, неизвестный — пустой результат | `ToolForecast[]`: ref,indicator,period,value,unit,doc_id,doc_title,page; note опционален |
| `GET /market_data` | По описанию indicator=`key_rate\|usd_rub\|eur_rub\|cny_rub`; days 30/365. Handler не проверяет enum: неизвестный indicator даёт пустой ряд | `ToolMarket`: ref,indicator,points:[{date,value}] по возрастанию даты |
| `POST /log_step` | JSON `LogStep`: kind=`plan\|llm\|check\|final`, title; опционально detail произвольного JSON-типа, model,tokens_in,tokens_out,cost_rub | HTTP 204; лимит тела 1 MiB; токены 0…2³¹−1, стоимость 0≤cost_rub<1 000 000 |

Источники: [типизированные ответы](ml-handoff/reference/internal/mlapi/tools.go#L8), [реальные обработчики](ml-handoff/reference/internal/api/tools.go#L231), [log_step/checkStep](ml-handoff/reference/internal/api/tools.go#L76), [OpenAPI Tool API](ml-handoff/reference/contracts/openapi.yaml#L167). Для числовых query-параметров отсутствующие, нечисловые и ≤0 значения заменяются defaults, превышение обрезается до максимума — [queryInt](ml-handoff/reference/internal/api/server.go#L194).

Инструментов произвольного SQL, веб-поиска, отправки писем, изменения клиентских данных или выполнения банковской операции сейчас нет. GET-вызовы backend журналирует сам; ML отдельно передаёт план, LLM/самопроверку/финал через `log_step`. Событие SSE `step` само по себе не заменяет запись расхода LLM. Единственная запись через перечисленный Tool API — технический журнал. Расход `/enrich` этим способом не передаётся: в запросе разметки нет tools-токена.

## 5. Что реально проверяется и чего это не гарантирует

JSON Schema фиксируют ожидаемый формат, но текущий клиент декодирует ответы в Go-структуры; автоматического запуска JSON Schema validation на этих HTTP-ответах нет. Неизвестные поля игнорируются, отсутствующие получают zero value. Поэтому nullable-массивы, диапазоны чисел и обязательность полей нельзя считать уже гарантированными runtime. Backend дополнительно нормализует списки при сохранении и фильтрует claims.

[validate/filterClaims](ml-handoff/reference/internal/api/insights.go#L150) разрешает refs через [resolve](ml-handoff/reference/internal/api/insights.go#L462), убирает неизвестные ссылки и отбрасывает утверждение, если источников не осталось; `alfa_analytics` требует хотя бы один `chunk:`/`forecast:`, `fact` — `news:`/`market:`/`counterparty:`, неизвестный kind отбрасывается. `model` может ссылаться на любой известный поддерживаемый ref. Ссылка на контрагента разрешается только из профиля текущей компании.

Это **структурная проверка существования и типа источника**, а не семантическая проверка, что источник подтверждает текст, цифру, причинную связь или актуальность вывода. Она не требует, чтобы ref действительно был получен инструментом именно в этом запуске, и не навязывает `alfa_analytics` всем элементам `bank_view`. `stale` передаётся в данных, но автоматического запрета устаревших материалов в фильтре claims нет. В чате фильтруется `claims`, а свободный текст `answer` сохраняется без смысловой проверки и не переписывается после удаления claims. [chat response processing](ml-handoff/reference/internal/api/insights.go#L378).

## 6. Нынешняя заглушка и границы совместимости

`rules-stub` / `stub-v1` — **без генеративной модели**: [Enrich](ml-handoff/reference/internal/mlstub/enrich.go#L1) размечает по префиксам слов в заголовке, summary и первых 1500 символах body; key_facts — первые два предложения summary либо заголовок; importance — формула правил. Это не NER/классификатор с измеренным качеством.

[Agent.Run](ml-handoff/reference/internal/mlstub/agent.go#L18) выполняет фиксированный сценарий Tool API, берёт до трёх факторов, по первым двум ищет аналитику/прогнозы и подставляет [шаблоны рисков, возможностей и действий](ml-handoff/reference/internal/mlstub/templates.go#L1). [compose](ml-handoff/reference/internal/mlstub/agent.go#L258) считает confidence эвристикой по количеству bank_view и relevance, затем ограничивает 0,95; это не калиброванная вероятность. Самопроверка заглушки проверяет наличие блоков/ссылок, не смысл. В SSE намеренно добавлена задержка 150 мс на шаг для демонстрации интерфейса.

[Agent.Chat](ml-handoff/reference/internal/mlstub/chat.go#L13) выбирает ветку по словам «курс», «ставка», «поставщик», «источник»; иначе возвращает один найденный фрагмент аналитики при достаточном score. Переданная история не используется для диалогового рассуждения. Заглушка показывает сквозную интеграцию и формат, а не качество персональной аналитики.

Без адаптера или согласованного изменения backend нельзя менять:

1. Пути/методы ML endpoints, HTTP 200 как успешный статус, JSON-имена и типы полей, режим SSE и итоговое событие `insight`.
2. Шесть блоков Insight, типизированные claims и формат refs. Нельзя заменять ref на URL или писать собственную «позицию банка» с `kind=alfa_analytics` без материалов банка.
3. Имена факторов и их порядок, нормализацию стран/валют/ОКВЭД: от этого зависят существующие profile/scoring/filtering, а не только отображение текста.
4. Изоляцию данных через run-token, переданный tools base URL и типы ответов Tool API; журналирование вызовов модели, если нужен корректный текущий учёт расхода.
5. Ожидаемые таймауты и завершение потока: текущий backend не поддерживает асинхронную очередь с 202/polling или возобновление оборванного SSE. Версионирование внешним полем/новым envelope также требует адаптации; текущие `model` и `prompt_version` уже сохраняются для результата.

Улучшение моделей, промптов, выбора инструментов, качества формулировок и честное заполнение `limitations` допустимо внутри этих границ. Наличие текущего поля/заглушки не означает, что соответствующая продуктовая гипотеза или целевая ответственность ML утверждена.
