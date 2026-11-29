# Alf / Альфа Хак — контекст проекта

## Что это

Персонализированная новостная аналитика для руководителей компаний (хакатон «Альфа Хак», финал КИБ).
Стек: Go backend (PostgreSQL+pgvector, сборщик RSS, профайлер CSV, пайплайн, API) ↔ Python ML (FastAPI,
`/v1/rank`, `/v1/insight`, `/v1/chat`, `/v1/assess`, `/v1/research`, `/v1/preview`, `/v1/collection`)
↔ Qdrant 1.20 + TEI (bge-m3, CPU) + LLM-шлюз (DeepSeek V4.1 Flash / GLM-5.3-Flash).

## Ветки и версии

- Отборочная версия для жюри: `main@01c80d7b1ee78e218d2647920fb61dea54c70da5` — НЕ трогать, это эталон сравнения.
- Рабочая ветка `ml` включает `33bc6a7` (единый приоритет и выделение верификации), `ae6c7fc` (даты), `e64fa0a` (правило ЦБ с известной ошибкой классификации прогноза ВВП) и `db86384` (откат reclassify).
- Незакоммичено в `ml`: `ml/bench/benchmark-v4.json`, `labeling/rubric_v4_dev.md`, `v4_dev_manifest.json`, `v4_dev_audit.json.gz`, `scripts/bench_v4.py`, правки `bench.py`.

## Документация (корень workspace, не в репо)

- `ML_SYSTEM_REFERENCE.md` — справочник полей и потоков данных (начинать отсюда).
- `ML_SYSTEM_PROTOCOLS.md` — HTTP-контракты и полные системные промпты.
- `ML_JURY_FINAL_PLAN.md` — план по замечаниям жюри (L1–L5 лента, A0–A3 разбор, priority, agent.py).
- `ML_FINAL_STRATEGY.md` — стратегия, PR #7, Qdrant/BM25, план пилота 3–6 мес.
- `ML_BENCHMARK_V3_V4.md` — методология бенчмарков v3/v4, метрики, команды запуска.
- `BENCH_RESULTS_2026-10-26.md` — октябрьские результаты (исторические).

## Бенчмарк — ключевые факты

- v3: 485 новостей, 34 ленты, 35 разборов, 16 чатов; эталон размечен слепыми ИИ A/B + арбитраж (НЕ людьми).
- v4 (`benchmark-v4.json`): те же данные + метки `jury_v4` (scope/region_codes/markets_gold/event_stage/action_mode).
  Срез `v4-dev` — 84 публикации, 336 пар (290 `none`, 14 `direct`, 32 `conditional`), одна положительная пара `company_wide` и 38 основных разборов.
- Запуск из `alf/ml`: `python -m scripts.bench --file benchmark-v4.json --slice v4-dev --only rank,insight,research --estimate`
  (`--estimate` = смета без вызовов LLM). Сначала `--only contracts` — бесплатно.
- `company_wide_coverage` на v3 проверяет охват одного решения ЦБ. В эталоне 19 положительных пар по шести публикациям. 52 пары имеют `link=conditional`. При нулевом знаменателе раннер возвращает `1.0`, в отчёте указываем «не измерено».
- `none_in_feed_share` считается среди размеченных пар `none`. Для фактического топ-5 API считаем отдельно `nDCG@5`, `Precision@5` и долю нерелевантных карточек.

## Архитектурные договорённости (из планов)

- Python считает `score` для допуска и `priority` с ролевым бонусом +0,15 для порядка выдачи. Go использует сохранённый `priority`. Для старых записей оставлен расчёт в SQL при отсутствии поля.
- Верификация вынесена из `agent.py` в `verification.py`. Эксперимент A1 с проверкой применимости действий предстоит провести.
- Регион: сначала L2 на ручной разметке (потолок эффекта), потом L3 — `enrichment.geography` {scope, region_codes, territory, evidence_quote}.
- В предварительном ноябрьском срезе два слепых прохода охватили 48 событий, 144 пары и 25 разборов. До итогового прогона сверить семейства событий с октябрём, зафиксировать доказательства для разборов и собрать размеченные пулы для ленты. Проверка `company_wide` на новых событиях требует положительных кейсов и необязательна для регрессии по ставке на v3.

## Обновление перед пушем

Правило для этого репозитория по указанию пользователя от 29.11.2026.

1. Перед пушем выполни `git fetch origin --prune` и сравни локальные коммиты с целевой веткой на GitHub. Для выкладки главного сайта сверься с `origin/main`.
2. Если на GitHub появились новые коммиты, подтяни их локально, сохрани рабочие правки и разреши конфликты. Проверь итоговый diff и запусти проверки по затронутым участкам.
3. После успешных проверок сразу пушь согласованные изменения обычным пушем. Если GitHub отклонил пуш из-за новых коммитов, повтори получение, объединение и проверку. Для выкладки доведи изменения до `main` по действующим правилам ветки.
4. Пуш в `main` запускает `Deploy main`. Дождись успешной выкладки и проверь изменение на главном сайте. Если CI пропустил выкладку из-за более нового коммита, проверь, что выложенная версия включает нужные изменения. [Workflow](.github/workflows/deploy.yml) · [Релизный реестр](PROD_RELEASE.md)

## Сервер финала и деплой

- Сервер жюри: `217.25.93.239` (TimeWeb `spb-3-vm-54ze`), 8 CPU / 32 GB / 160 GB NVMe. SSH-ключ `~/.ssh/kib_jury_key`.
  **Доступ только через SOCKS5-прокси** `45.130.130.110:8000` (сервер геоблочит RU IP; GitHub Actions в whitelist).
  Команда: `ssh jury` (host в `~/.ssh/config`, ProxyCommand `~/.ssh/socks_ssh.py`). Прокси медленный (~85 КБ/с)
  и sshd штрафует частые подключения (KEXINIT без ответа ~10+ мин) — коннектиться редко, всё делать за один сеанс.
- На сервере: prod = релиз `main@70fe6b4` (CI-деплой, `/opt/alf-deploy/current`, compose-проект `alf`, nginx 443→api:8080).
  Dev = `/opt/alf-dev/src` (копия релиза + `git apply ml.patch` + untracked tar), проект `alf-dev`,
  env `/opt/alf-dev/.env`, compose `-f docker-compose.yml -f docker-compose.dev.yml`, порты api 8180 / pg 5433 /
  qdrant 6334 / embeddings 8181 (всё на 127.0.0.1). `/etc/docker/daemon.json` = registry-mirror mirror.gcr.io
  (docker.io напрямую с сервера не открывается). TEI-модель общая: `/opt/alf-model/bge-m3`.
- Код на сервер попадает дельтой: `git diff origin/main --binary > patch` + tar untracked-файлов (репо приватный,
  клона на сервере нет).
- LLM-шлюз: `https://alfahack-gateway26.ru/v1`, ключ в `.env.dev` (gitignored). Лимит ~600 ₽/день на команду, 6 моделей.
- Runbook: `DEPLOY.md`. Стратегия и открытые вопросы — раздел «Порядок на финал» в `ML_FINAL_STRATEGY.md`.

## Результаты офлайн-экспериментов (rank_lab, frozen rank-20261026-122857, v4-dev)

- L1 потолок отрасли (`oracle_markets`, ручные markets_gold): nDCG@5 0.565 → **0.652 (+0.087)**, precision +0.055,
  recall +0.048, none_in_feed_share 0.193→0.183. Потенциал извлечения рынков реальный — приоритетная цель L1-разбора ошибок.
- L2 регион на ручной разметке (приоритет ±Δ, 11 новостей с region_codes из 84):
  - бонус за совпадение — эффекта нет (match-кейсов в топ-5 почти нет);
  - штраф за доказанное несовпадение (scope=limited + коды, компания в другом субъекте) −0.05: **+0.018**;
  - штраф только для `event_stage ∈ {decision, proposal}` −0.10: **+0.019** — лучший вариант, не трогает
    наблюдения/прогнозы (инцидент в Омске grade=1 для CFO Татарстана — межрегиональный канал, штрафить нельзя);
  - федеральные/unknown/not_applicable сигнала не дают. Коды — формат ГИБДД (`COMPANY_REGION_CODES` в rank_lab.py).
- Оговорки: эффект мал, знаменатель region_codes тонкий — проверять на holdout; L3 (реальное извлечение
  `enrichment.geography`) ещё не реализовано в классификаторе.


## Результаты экспериментов prod-кандидатов (2026-11-27/28, v4-dev, 38 кейсов)

- **A: action triage (ACTION_CHECK=1, `-ac3`) — ПРИНЯТ.** Triage act/check/abstain перед DRAFT,
  verify остаётся вторым фильтром. Прогоны a0: ac2 pass=17/final=6/judge=0.801 → triage2
  pass=20/final=11/judge=0.824 (судья Kimi K2.6, scripts/judge_queue.py). Пустых actions 3 — все обоснованные.
- **Б: self-repair (SELF_REPAIR=1) — НЕ ПРИНЯТ в широком виде.** v1 (триггер на любой снятый claim):
  judge 0.887 и critical 48→29, но pass 20→16 — перегенерация провоцирует числа/даты вне источников
  (numbers_in_sources). v2 (триггер только all-actions-removed): 1/38 кейсов, в пределах шума —
  оставлен за флагом, по умолчанию выключен.
- **В: link-check ленты (scripts/link_check_lab.py) — КАНДИДАТ, +0.047 nDCG@5.** LLM-вердикт
  direct/indirect/none + обязательные факты для топ-10 каждой ленты на frozen rank-v7:
  sort_only (direct→indirect→none, ничего не удалять) nDCG@5 0.612→0.659, recall не упал,
  потерь полезных топ-5 = 0. Удаление none не нужно. До прода: интеграция в ranker + кэш по
  (story, company, role), проверка на holdout/ноябрьском срезе.
- **Внимание: дисперсия прогонов ±2–4 pass** между одинаковыми конфигурами — одиночные замеры
  на 38 кейсах слабо различают варианты; для решений нужен повтор или судья.
- **ac3 подтверждён повтором (triage3):** pass=21, pass_final=11, judge=0.859, 21.4 ₽
  (triage2: 20/11/0.824). Два прогона ac3ны: pass 20–21, final=11 — эффект triage реальный.
- **L1 рынки — rank-v7.2 в коде, эксперимент закрыт (сверка 28.11, lab/l1-recon).**
  Реконсиляция frozen единым гридом baseline+oracle_markets на v4-dev:
  rank-v7 0.612/oracle 0.669 (+0.057); **rank-v7.1 0.634/oracle 0.640 (+0.006 — лучший
  baseline, markets-щель почти нулевая)**; rank-v7.2-patch 0.598 (+0.056);
  rank-v7.2-markets-only 0.620 (+0.049); rank-v7.3b 0.594 (+0.053).
  Качество markets vs markets_gold (76 новостей): v7 F1 0.745/22 расх., v7.1 F1 0.787/18,
  **v7.2 F1 0.787 R 0.881/17 — лучшее**, v7.3b F1 0.766/20. Вывод: «+0.049 остаток»
  из прошлой записи — артефакт сравнения с markets-only патчем на v7-базе, а не реальная
  щель лучшего классификатора; v7.1/v7.2 уже сняли почти весь oracle-эффект (+0.022
  к baseline от v7 к v7.1). Провал v7.2-patch 0.598 — НЕ регресс markets: markets-only
  патч дал +0.008, а полные прогоны v7.1↔v7.2 различаются в 48/76 новостей по
  не-market полям (entities 21, key_facts 16, importance 15) — дисперсия LLM, как у
  ±2–4 pass. Оставшиеся 17 расхождений v7.2: ~12 over-prediction (новости об одной
  компании/поручения/лицензии получают рынок вопреки промпту), ~3 missing
  (АвтоВАЗ+finance, coke fuel-vs-metals, ПВЗ realty-vs-ecommerce), ~2 вероятных
  дефекта gold (облигации эмитентов relevant=false, но gold=[finance]). Дальше —
  потолок эталона; промпт не крутить без новых gold-исправлений.
- **Link-check тюнинг (бесплатно, кэш вердиктов):** продовые бонусы 0.20/0.08 давали +0.033;
  плато sort_only (+0.047) достигается при direct≥0.5 — выставлено LINK_BONUS 0.5/0.2/0.
  indirect-only бонус вредит (0.536), штраф за none не нужен.
- **L3 geography — rank-v7.3:** классификатор отдаёт geography {scope, region_codes(ГИБДД),
  territory, evidence_quote}; промпт-блок в конце SYSTEM. rank_lab: GEO_SOURCE=clf.
  Замер (frozen v7.2+geo, изоляция от дрифта): штраф mismatch −0.10 → +0.007 nDCG@5;
  oracle по jury_v4 — +0.019, классификатор покрывает ~треть. В прод-ранкер не заведён.
- **repair-v3 (SELF_REPAIR=1, только actions) — ОТКЛОНЁН.** pass=16, pass_final=10,
  judge=0.829 (triage3: 21/11/0.859). Триггер сработал ~1/38 — дельта в пределах
  шума, механизм вреда v1 устранён, но и пользы нет. SELF_REPAIR оставлен за флагом, off.
- **best-of-2 (DRAFT_BEST_OF_2=1) — ОТКЛОНЁН.** pass=15, pass_final=6, judge=0.791,
  critical=43: детерминированный арбитр выбирает «больше утверждений» → больше
  critical-ошибок судьи. Дороже (30 ₽ vs 21 ₽) и хуже.
- **CHAT_VERIFY=1 — ОТКЛОНЁН (2 чистых A/B на чате v4, 19 кейсов, judge kimi).**
  pass чата: base 0.684/0.684 → verify 0.526/0.579 (−0.13, стабильно в обоих прогонах);
  judge_score 0.892→0.898 (шум), critical 31→18 суммарно. Проверка утверждений режет
  claims, нужные must_any/numbers-проверкам, — формальный pass падает, содержательного
  выигрыша нет. Флаг оставлен, по умолчанию off.
- **Link-check глубина:** пул кейса v4-dev ~12–15 новостей; --top 25 добавил всего
  6 новых проверок — углублять некуда, TWO_STAGE не нужен на этом срезе.
- Прогоны 2026-11-28 ~10:00 UTC: report-20261128-1012 (base) / -1023 (verify).
  В 09:40 был аутедж шлюза (Caddy 502 ~30 мин) — report-0940 мусорный, не учитывать.
- **Внимание-2: шум одноконфигурационных прогонов ещё больше — pass 21 vs 16
  на одном и том же ac3 (repair3 ≈ triage3 + 1 срабатывание). Дельты <5 pass
  на 38 кейсах не различимы; для решений — повторы или судья.
- Судья офлайн: `python -m scripts.judge_queue <queue.judge.jsonl> --merge <a0-отчёт>.json`
  (Kimi K2.6 через gateway, ~0.64 ₽/кейс, judged-кэш *.judge.judged.jsonl).
- **Релизный реестр:** `PROD_RELEASE.md` в корне — что из `ml` уходит на прод при
  merge в main, какие флаги и как включать. География теперь за `CLASSIFY_GEO=1`
  (дефолт off): rank-v7.3 активируется только env-флагом, без него промпт = v7.2.
- **Часть A гипотез (2026-11-28, детали — `ML_HYPOTHESES.md` корня workspace):**
  oracle_link +0.136 — связь доминирующий резервуар ошибки ленты; listwise
  реранкер 0.657 за ~21 вызов; комбо judge+listwise+frida 0.701 (в кэше,
  `scripts/combo_lab.py`); event_stage добавлен в классификатор (rank-v7.4/7.5,
  acc 83% vs gold) но stage-скоринг отклонён (рычага нет даже на oracle);
  self-consistency classify отклонён (шум — дрифт промптов, не sampling);
  LTR-lite на 121 строке отклонён (даже gold-trained 0.641 < ручной комбо);
  ASSESS_RETRY=1 отклонён (unknown — честные воздержания, не баг цитат);
  best-of-2 арбитр v2 (dropped в ключе) — не лучше одиночного draft, off.
  MECH_CALL=1 реализован (риски/возможности отдельным вызовом по проверенному
  механизму), измерен и отклонён — см. запись ниже.
- **Link-check prompt-search (28.11, вторая волна):** v1 sort_only 0.659 (P=0.51/R=0.98 vs gold),
  v2 жёсткий механизм 0.648 (P=0.73/R=0.48 — переусердствовал: gold conditional = «механизм
  правдоподобен, не доказан», нельзя в none), v3 механизм→факт профиля 0.658 (P=0.69/R=0.74).
  **Ансамбль большинства v1+v2+v3 — sort_only 0.678**, лучший одиночный link-сигнал; в комбо
  со стеком слабых сигналов saturates ~0.703. drop_none вредит recall — только sort_only/bonus.
  Скрипт: `link_check_lab.py --prompt v1|v2|v3|ens --ensemble maj|min|max|sum2|sum3`.
- **MECH_CALL=1 — ОТКЛОНЁН, подтверждено офлайн-судьёй Devin (29.11).**
  A/B v4-dev insight: pass 13 vs 12; Kimi на 17 общих 0.877 vs 0.886.
  Полный прогон через субагентов-судей (рубрика rubric_judge.md, 10 батчей,
  `ml/bench/judge-devin/`): на 32 парных кейсах mech **проигрывает** —
  judge_score 0.840 vs 0.866 (−0.045 mean delta, wins 9 / losses 19),
  critical 21 vs 15. Флаг остаётся за MECH_CALL=1, по умолчанию off.
  Побочная находка судьи: доминирующий паттерн critical в ОБОИХ прогонах —
  выдуманная атрибуция bank_view к чужим chunk (chunk:640 = обзор золота,
  chunk:659 = «Российская сталь» 2021 выдаются за макрообзоры 2026;
  ~15+ кейсов). Верифицировано офлайн 29.11 (H-BV1): пул bank-чанков
  крошечный — 9 уникальных chunk на 76 кейсов, retrieval не различает
  механизмы; 9+9 кейсов имеют ПРОТИВОРЕЧИЕ «bank_view заполнен +
  limitations „нет материалов“»; ~1/3 chunk-цитат bank_view ссылаются на
  названия документов, которых нет среди источников кейса.
  **Фикс реализован за флагом `BANK_TITLE_CHECK=1`** (claims.py):
  название документа в «…» после слов обзор/материал/прогноз/бриф и т.п.
  обязано дословно быть в тексте цитированных источников — офлайн-реплей
  на 76 кейсах режет ровно сфабрикованные атрибуции (10+9 claims),
  ложных срабатываний не выявлено. Эффект на judge не измерен — нужен
  insight-прогон при окне бюджета.
  risks_expect=0.0 в обоих (драфт over-generates риски на позитивных
  событиях — отдельная проблема, mech_call лечит только пустые блоки).
- **Офлайн-судья = Devin-субагенты (работает без LLM-бюджета).**
  Паттерн: очереди `bench/judge-queue-*.jsonl` → нарезка на батчи по ~8
  кейсов в `bench/judge-devin/<tag>-NN.txt` → background subagent_explore
  с рубрикой `bench/labeling/rubric_judge.md` → JSONL
  `{"item","scores","critical"}`. Агрегация = `score_of` из judge_queue.py
  (score/2·n_criteria). ВАЖНО: судья Devin ≠ Kimi — числа между судьями
  не сравнивать, только A/B внутри одного судьи.
- **Бюджет-2:** лимит 700₽ исчерпан (705.7/700), сброса в 00:00 МСК не было —
  окно не суточное или rolling. base-очередь 2128 досужена Devin'ом полностью
  (Kimi-кэш 17/38 сохранён в judge-queue-20261128-2128.judged.jsonl).
- **Локальный bench insight/impact:** нужен туннель к dev-инстансу:
  `ssh -N -L 16334:127.0.0.1:6334 -L 18181:127.0.0.1:8181 jury`, затем
  `QDRANT_URL=http://localhost:16334 EMBEDDINGS_URL=http://localhost:18181`.
  Внимание: dev-Qdrant analytics corpus ≠ benchmark corpus_version — warning,
  возможен дрифт результатов.

## Правила работы

- Одна ML-ветка `ml`, один репозиторий. Коммиты «перенос поведения» и «улучшение качества» — РАЗДЕЛЬНО.
- Дешёвое сначала: контракты → rank_lab на frozen-разметке → малые LLM-прогоны с `--limit`/`--max-rub`.
- Не вызывать LLM без сметы и лимита; следить за общим ключом LLM (RANK_DAILY_BUDGET_RUB=100, INSIGHT=350).
- Секреты только через env (.env), не коммитить.
- **FRIDA-Decisions-V2 (ai-forever, Apache-2.0) — eval link-check, 28.11.**
  Модель decision-типа (не генеративная): state + questions (noul/choice/score/ranking),
  скоринг без генерации. CPU-инференс через transformers pipeline (vLLM-плагин — только CUDA),
  fp32 на 8 ядрах: noul ~5с/вопрос при батче 20, score ~12с/вопрос.
  - Рабочая ориентация: state=ПРОФИЛЬ КОМПАНИИ, questions=новости (с role в тексте вопроса).
    Обратная (state=новость) и мета-инструкции не работают — модель оценивает
    утверждения, а не следует инструкциям.
  - noul «есть ли связь» — слабо (nDCG 0.593 < base 0.612).
  - Декомпозиция на 3 атомарных noul (sector/geo/mechanism): min_all bonus → 0.662.
  - score 4 уровня (none/thematic/indirect/direct): **лучший вариант, nDCG@5 0.665
    при alpha=0.1**, ни одного регресса по кейсам; плато alpha 0.08–0.2.
    Отделение классов: direct 1.27 / indirect 0.68 / none 0.40.
  - choice direct/indirect/none — коллапс в none, непригоден.
  - Прогоны: scripts/frida_*_eval.py на сервере /opt/frida (venv py3.12+torch-cpu+transformers 5.24.1,
    модель /opt/frida/model = FRIDA-Decisions-V2-1.8B); данные bench/lab/frida-*.json.
  - 28B-A2.5B не тестировалась: 27.9GB BF16 не влезает в 21GB свободной RAM,
    Q4-рантайма под кастомную архитектуру нет.
  - Широкое покрытие ЗАВЕРШЕНО (532/532, frida-wide-score.json): 17 релевантных
    пар были ниже топ-10 LLM-проверки; FRIDA даёт им score 0.01–1.16 (слабо,
    топ-скоры ~2+). Полный пул bonus alpha=0.1 → nDCG@5 0.665 (=top-10 результат).
    judge+frida bonus → 0.697 (=ансамбль судей). FRIDA — слабый, но бесплатный
    recall-сигнал; основная ценность — замена LLM link-check на полном пуле.
- **Эксперимент E claims-first (CLAIMS_FIRST, 28.11) — ОТКЛОНЁН.** Перед черновиком
  извлекаются факты-белый список; bench v4-dev insight: pass 0.553 vs 0.632 без него,
  risks_expect 0.0 vs 0.5 (блок рисков пустеет), numbers_in_sources даже хуже
  (0.763 vs 0.868). Флаг оставлен выключенным (default 0), код — agent.py CLAIMS_SYSTEM.
- **Судья 0/1/2 топ-15 (judge15_lab.py, 28.11): nDCG@5 0.691 vs base 0.612**
  (+0.079 — лучший сигнал после формулы; link-check давал +0.047→0.659).
  Все 9 gold-grade-2 получили judge=2 (полный recall топ-оценки), но judge≥1
  на 66 gold-0 — высокая чувствительность, низкая точность; сортировка выигрывает
  именно на верху. 121 вызов classify_model ≈ копейки. Ждёт проверки на holdout.
- **LTR-диагностика (ltr_diagnostic.py):** формула нетронута (0.607), LTR 0.43-0.45;
  ансамбль formula+0.05×GBM 0.641 — остаточный сигнал есть, замены нет.
  semantic-компонент почти без важности (0.006).

## Правило: FRIDA — только llama.cpp в q8

- FRIDA (Decisions/V2 и любая ещё) запускать ТОЛЬКО через llama.cpp GGUF Q8_0.
  Запрещены HF transformers на CPU: bf16 не выдал ни чанка за 7 мин; fp32 ~170с/чанк;
  torchao int8wo на QEMU-CPU (только AVX2, без VNNI/AMX) МЕДЛЕННЕЕ fp32 (~2x, проверено 29.11).
- Бэкбон FRIDA-Decisions-V2 = Qwen3.5-2B finetune (qwen3_5 VL, hybrid
  linear-attention) — llama.cpp поддерживает arch `qwen35` с b7990; decision-head
  кастомный Linear(2048→1) — скоринг опций клиентский поверх last-token embedding.
- Рабочая схема на сервере (проверено, паритет с HF fp32 Δ~0.02):
  /opt/frida/frida-v2-q8_0.gguf → llama-server --embeddings --pooling last
  **--embd-normalize -1** (критично! дефолтный L2-norm ломает скоры ~1.0 на всё)
  -c 8192 -ngl 0 --port 8095; клиент /opt/frida/eval_frida_llama.py
  (ids из transformers DecisionConfig.prepare_inputs → /embedding → head·h+b → softmax).
  ~8-10с/пара, 121 пара ≈ 20 мин. Артефакты: /opt/frida/llama.cpp (b12843 бинари),
  /opt/frida/llama-src (конвертер), /opt/frida/frida-gguf-src (prep+head.pt).

## Holdout-ранк на ноябрьских данных прода (2026-11-28, learned-ранкер)

- Данные: `alf/bench/holdout-work/{x_news,x_profiles}.json` — выгрузка прода 19–28.11
  (`scripts/holdout_export.py`, read-only). Пайплайн: `scripts/holdout_rank_lab.py`
  (`build` → label-input; `score` → метрики). Рабочие файлы: `alf/bench/holdout-work/holdout-rank/`.
- Срез: 29 сюжетов (rep по story_id, ≤3/день) × 14 профилей benchmark-v4, роли ≤2 на компанию → 21 кейс.
- Разметка: 2 независимых Devin-прохода по rubric_link.md (28 субагентов, 0 ₽),
  сведение agree→value / pending→min: 562 agreed + 47 pending из 609 grade-пар.
- **Результат (честный holdout, вне обучения CatBoost):**
  formula nDCG@5 **0.420** / P@5 0.143 / R@5 0.363;
  learned (p≥0.3, порядок по p) nDCG@5 **0.575** / P@5 0.238 / R@5 0.543;
  по кейсам wins 11 / losses 3 / ties 7. learned-ранкер подтверждён на свежих данных.
- Оговорки: prod-enrichment без geography/effective_date (часть фичей в 0 — сдвиг vs train),
  один представитель на сюжет, метки — Devin-судьи (не люди), pending→min.

## Holdout-бенчмарк benchmark-holdout.json (2026-11-29, adjudicated A/B разметка)

- Сборка: `scripts/holdout_build.py` → `ml/bench/benchmark-holdout.json` (коммит b086653).
  60 новостей (48 событий с jury_v4-метками), 115 профилей, 14 rank-кейсов
  (144 пары, 18 позитивов), 25 insight-кейсов. Метки — два слепых ИИ-прохода A/B
  + targeted_ai_adjudication (НЕ люди, provisional). 20/60 новостей snippet-only.
- Frozen: `bench --only rank` → `frozen/rank-20261129-011851.json` (1.68 ₽),
  relevance долит `holdout_build.py --frozen`.
- **Результаты rank-оценок (feed_sim, 111 размеченных пар):**
  formula admitted nDCG@5 0.615 (P=0.16/R=0.68); admit-all порядок 0.793;
  learned admit-all (порядок по p) **0.848**; pair AUC 0.794.
  **ВАЖНО — фикс метрики 29.11:** feed_sim молча выбрасывал кейсы без допущенных
  пар, поэтому ранние числа learned были завышены: learned@0.3 = **0.450**
  (не 0.70), @0.5 = **0.436** (не 0.76), @0.1 = **0.746** (R=0.89, P=0.26).
  Вывод пересмотрен: порядок по p — лучший (0.848), но admission-порог
  min_p=0.3 на holdout голодает (p-дистрибуция на snippet-новостях смещена
  вниз); @0.1–0.15 даёт recall 0.86–0.89 выше формулы. Точное значение порога
  подогнано на 14 кейсах — для прода снимать p-гистограмму на живых данных.
  Скрипт: `scripts/learned_eval.py --file benchmark-holdout.json --frozen rank-20261129-011851.json`.
- **Link-check v1** (`link_check_lab --file benchmark-holdout.json --frozen rank-20261129-011851.json --tag holdout`):
  36 проверок, base 0.569 → sort_only/drop_none/rerank **0.591** (+0.022), потерь
  полезных топ-5 = 0. Эффект меньше v4-dev (+0.047), но направление то же.
- **Judge15** (`judge15_lab ... --tag holdout`): 36 проверок, base 0.569 →
  sort **0.589** (+0.020), bonus_0.5 0.589. Тоже положительно, слабее v4-dev (+0.079).
- Осторожно: 14 кейсов / 18 позитивов — шум велик, дельты ±0.02 на грани значимости.
- **Insight на holdout (25 кейсов, ~11 ₽/прогон):**
  base pass **19/25**, numbers_in_sources 0.84; `BANK_TITLE_CHECK=1` pass **16/25**,
  numbers 0.76 — A/B **не подтвердил** пользу флага (в пределах шума ±2–4, но и
  выигрыша нет). Важно: доминирующий фейл — bank_view-claim с **реальным** названием
  документа («Макростатистика 7М26», «Потребление на пике», «Инфляция 25–31 августа»),
  но выдуманными числами/датами внутри — BANK_TITLE_CHECK такое не ловит (проверяет
  только наличие названия в источниках). Числа при этом отсекает numbers_in_sources —
  защита работает. Отчёты: report-20261129-0133 (base) / -0137 (flag).
  Вывод: BANK_TITLE_CHECK **не включать** в прод на этих данных; офлайн-реплей
  завысил эффект (режет только полностью выдуманные названия).
- **Дешёвые гипотезы H1/H5/H6 (`scripts/hyp_lab.py`, holdout + v4-dev frozen):**
  role-macro ярус для link=none — нулевой эффект (порог слишком строгий, релевантных
  кандидатов нет); штраф «только фактор» (sector=geo=0) — вредит на обоих срезах;
  markets-guard len(markets)>N — no-op. Шум ленты сидит в link-детекции (H2),
  не в этих ручках. План экспериментов: `HOLDOUT_EXPERIMENTS_PLAN.md` (корень).
- Не сделано: chat/research пусты, company_wide не измеряется (все false),
  must_any/bank_docs_any не настроены.

- **BANK_TITLE_CHECK — финальный A/B на v4-dev (Devin-судья, 38+38 кейсов,
  29.11): НЕ включать.** Очереди judge-queue-20261129-0011 (base) и -0017
  (flag, worktree ml@beab665) досужены 10 субагентами по рубрике
  rubric_judge.md; оценки в `ml/bench/judge-devin/{flag,b011}-*.judged.jsonl`
  (входные ответы — однострочный JSON 6–10К симв., для чтения сделаны
  `*-r.txt` с pretty-print; два судьи сначала уперлись в усечение read —
  b011-01/03 пересужены по -r версиям). Итог: base judge_score **0.900**,
  critical 14; flag **0.836**, critical 20; парная дельта по 32 кейсам
  (item id различаются между прогонами — пара по title+company+role)
  **−0.053**, wins 9 / losses 16. Флаг режет claims с несуществующими
  названиями в bank_view, но фабрикации живут и в risks/opportunities/
  why_it_matters, а часть использует РЕАЛЬНЫЕ названия документов —
  судья ловит те же chunk:640/659/767-атрибуции в обоих прогонах.
  Два независимых среза (v4-dev + holdout 25 кейсов) согласованы:
  BANK_TITLE_CHECK в прод не идёт, флаг оставлен off.
