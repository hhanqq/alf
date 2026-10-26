# Точные токены выбранной Core Components

Проверено 23.10.2026. [JSON с 25 токенами и источниками](tokens/core-selected-tokens.json). Значения взяты из опубликованного кода пакетов, а не измерены по скриншотам. **Это доступная реализация выбранной дизайн-системы, не доказательство использования этих значений в production всех шести сервисов Альфа-Банка.**

## Версии и цепочка импортов

Исследованные версии: `@alfalab/core-components@50.37.0`, `themes@15.2.1`, `vars@11.4.1`, `typography@6.0.13`. [package.json Core](https://unpkg.com/@alfalab/core-components@50.37.0/package.json) объявляет зависимости **с `^`**, то есть допускает совместимые обновления: это не результат проверки установленного lockfile конкретного продукта.

- [Core `themes/corp.css`](https://unpkg.com/@alfalab/core-components@50.37.0/themes/corp.css) импортирует `@alfalab/core-components-themes/corp.css`.
- [Собранная тема corp 15.2.1](https://unpkg.com/@alfalab/core-components-themes@15.2.1/corp.css) содержит точные цветовые значения, базовые размеры/отступы/радиусы, семейства шрифтов и переопределения компонентов.
- [Vars `index.css` 11.4.1](https://unpkg.com/@alfalab/core-components-vars@11.4.1/index.css) импортирует `colors-bluetint.css`, `colors-addons.css`, `shadows-bluetint.css`, `border-radius.css`, `gaps.css`, `typography-vars.css`, `typography.css`, `common.css`, `mixins.css`. Его нельзя считать листом всех готовых значений без раскрытия импортов.
- [Typography 6.0.13](https://unpkg.com/@alfalab/core-components-typography@6.0.13/package.json) в служебных метаданных указывает `themesVersion:15.2.1`, но **`varsVersion:11.4.0`**. Это отличие от выбранного vars11.4.1 сохранено; оно не доказывает поломку или установленную версию потребителя.

Локальные копии и [SHA256 исходников](tokens/source-integrity.json) сохранены. Скачивание выполнялось по HTTPS с обычной проверкой сертификатов.

## Фон, текст, акцент и семантика

Источник всех строк: [corp.css 15.2.1](https://unpkg.com/@alfalab/core-components-themes@15.2.1/corp.css). Точные локаторы строк есть в JSON. RGBA сохранены без превращения в HEX: итоговый вид такого цвета зависит от подложки.

| Назначение | CSS-переменная | Точное значение |
|---|---|---|
| Светлый основной фон | `--color-light-base-bg-primary` | `#fff` |
| Светлый вторичный фон | `--color-light-base-bg-secondary` | `#f2f3f5` |
| Светлый основной текст | `--color-light-text-primary` | `rgba(3, 3, 6, 0.88)` |
| Светлый вторичный текст | `--color-light-text-secondary` | `rgba(4, 4, 19, 0.55)` |
| Светлый основной акцент | `--color-light-accent-primary` | `#ef3124` |
| Ошибка / негативный статус | `--color-light-status-negative` | `#ff4837` |
| Успех / позитивный статус | `--color-light-status-positive` | `#0cc44d` |
| Внимание | `--color-light-status-attention` | `#fa9313` |
| Информация | `--color-light-status-info` | `#2288fa` |
| Тёмный основной фон | `--color-dark-base-bg-primary` | `#121213` |
| Тёмный основной текст | `--color-dark-text-primary` | `rgba(255, 255, 255, 0.94)` |

Акцент и отрицательный статус имеют разные значения: нельзя автоматически использовать брендовый красный как цвет любой ошибки. В теме есть отдельные состояния hover/press/inverted и muted-подложки; таблица показывает базовые состояния, а не всю палитру.

**Графики:** в [colors-addons.css vars11.4.1](https://unpkg.com/@alfalab/core-components-vars@11.4.1/colors-addons.css) есть дополнительные именованные `graphic`-цвета, но строки явно отмечены **`/* deprecated */`**. Например, `--color-static-graphic-blue-maya: #7eb3ff` и `--color-static-graphic-green-jungle: #2fc26e`. Эти точные значения экспортированы в JSON с `deprecated:true` для прослеживаемости. Они **не подтверждают актуальную рекомендованную категориальную палитру**, порядок цветов серий или отображение графиков в конкретном сервисе. В изученных файлах отдельный современный набор `chart-*` не найден.

## Шрифты: system, Styrene и Alfa Interface Sans

Источник: [typography-vars.css 11.4.1](https://unpkg.com/@alfalab/core-components-vars@11.4.1/typography-vars.css); те же определения включены в corp15.2.1.

| CSS-переменная | Точный `font-family` |
|---|---|
| `--font-family-system` | `system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Helvetica, sans-serif` |
| `--font-family-styrene` | `'Styrene UI', system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Helvetica, sans-serif` |
| `--font-family-alfasans` | `'Alfa Interface Sans', system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Helvetica, sans-serif` |

В corp15.2.1 общий `--font-family` задан системным стеком. Отдельной переменной с точным именем `--font-family-brand` в изученном CSS нет; слово brand не следует превращать в выдуманный идентификатор.

[Типы Typography.Title 6.0.13](https://unpkg.com/@alfalab/core-components-typography@6.0.13/title/component.d.ts) допускают `font='styrene'`, `'system'`, `'alfasans'` и объект `{font:'alfasans',systemCompat:boolean}`. При этом опубликованный [TitleBase](https://unpkg.com/@alfalab/core-components-typography@6.0.13/title/component.js) по умолчанию выбирает **styrene**, а CSS-миксины `headline_*` ссылаются на `--font-family-styrene`. Наличие разрешённого значения alfasans само по себе не доказывает успешную загрузку этого семейства у потребителя. Типы, подключение шрифтов и вычисленный стиль в браузере — разные слои проверки.

Объявление семейства не содержит шрифтового файла и не гарантирует его загрузку: при отсутствии файла сработает fallback. Лицензия MIT в package.json библиотеки **не устанавливает права на файлы Styrene или Alfa Interface Sans**. Шрифтовые файлы не скачивались. Для названия нового семейства есть дополнительное редакционное подтверждение команды Альфа-Банка — [статья от 16.06.2026](https://habr.com/ru/companies/alfa/articles/1048062/); точные CSS-значения в этом исследовании подтверждены npm-пакетами.

## Типографическая шкала

Точные размеры из [typography.css vars11.4.1](https://unpkg.com/@alfalab/core-components-vars@11.4.1/typography.css). Это имена PostCSS-миксинов, **не CSS custom properties**. Форма «16/24» означает font-size16px и line-height24px.

| Миксин | Размер / строка | Вес | Семейство |
|---|---|---|---|
| `paragraph_primary_large` | 18/24px | 400 | system |
| `paragraph_primary_medium` | 16/24px | 400 | system |
| `paragraph_primary_small` | 14/20px | 400 | system |
| `paragraph_secondary_large` | 13/16px | 400 | system |
| `paragraph_secondary_medium` | 12/16px | 400 | system |
| `paragraph_secondary_small` | 11/16px | 400 | system |
| `paragraph_component_primary` | 16/20px | 400 | system |
| `paragraph_component_secondary` | 14/18px | 400 | system |
| `headline-system_xsmall` | 18/22px | 700 | system |
| `headline-system_small` | 22/26px | 700 | system |
| `headline-system_medium` | 30/36px | 700 | system |
| `headline-system_large` | 40/48px | 700 | system |
| `headline-system_xlarge` | 48/52px | 700 | system |
| `headline_xsmall` | 20/24px | 500 | Styrene UI |
| `headline_small` | 24/32px | 500 | Styrene UI |
| `headline_medium` | 32/40px | 500 | Styrene UI |
| `headline_large` | 40/48px | 500 | Styrene UI |
| `headline_xlarge` | 48/64px | 500 | Styrene UI |

У `headline_*` дополнительно `font-feature-settings:'ss01'`. Шкалы system и Styrene **не совпадают по геометрии**; простой заменой имени шрифта можно изменить вёрстку. Для accent/action-текста в тех же размерах предусмотрены веса700/500. Мобильные заголовки имеют отдельные миксины; таблица заголовков выше относится к desktop.

## Spacing, радиусы и высоты

Точные определения из [corp15.2.1](https://unpkg.com/@alfalab/core-components-themes@15.2.1/corp.css). Численные имена предпочтительнее старых алиасов, которые в файле помечены deprecated.

| Группа | Подтверждённая шкала |
|---|---|
| Положительные gaps | `--gap-0:0px`; затем `--gap-N:Npx`, где N = **2,4,6,8,10,12,16,20,24,32,40,48,56,64,72,80,96,128** |
| Отрицательные gaps | `--gap-N-neg:-Npx` для перечисленных N кроме0 |
| Радиусы | `--border-radius-0:0`; затем `--border-radius-N:Npx`, где N = **2,4,6,8,10,12,14,16,20,24,32,36,64** |
| Особые радиусы | `--border-radius-circle:50%`; `--border-radius-pill:99px` |
| Базовые высоты | `--size-xxs-height:32px`, xs40px, s48px, m56px, l64px, xl72px |

Примеры связей с компонентами в corp: `--button-m-size-border-radius:var(--border-radius-12)`; `--form-control-m-border-radius:var(--border-radius-10)`; `--plate-rounded-border-radius-desktop:var(--gap-16)`. Это показывает, почему нельзя назначать всем элементам один «фирменный радиус». Базовая высота `--size-m-height` также не доказывает высоту любой кнопки M без проверки конкретного компонента.

## Результат и границы

Экспортированы 25 опорных записей: 11 основных цветов, 3 семейства, 3 отступа, 1 радиус, 2 устаревших graphic-цвета с явным флагом и 5 типографических миксинов. Проверено соответствие экспортированных значений исходникам, версии и локальные файлы. Полные шкалы сохранены в CSS и таблицах выше. Версии в lockfile прототипа дополнительно сверены ниже; загрузка лицензированных шрифтов, фактические версии пакетов отдельных банковских сервисов и соответствие их production этим токенам не проверялись.

## Дополнительная сверка с предоставленным прототипом

Основной агент проверил `prototype/alf/web/package-lock.json`: зафиксированы ровно Core50.37.0, themes15.2.1, vars11.4.1 и typography6.0.13. Значения совпадают с исследованными версиями; SHA-256 lockfile записан в JSON. Это связывает токены с нашим снимком прототипа, но не с закрытыми production-кабинетами банка.
