# Публичная основа React UI-кита Альфа-Бизнес 5.0

Проверено 25.10.2026. Область: доступные пакеты, API, шрифты и подключение к Vite + Storybook. Приложение не изменялось; пакеты не устанавливались. По отдельному поручению три официальных файла шрифта сохранены в `ui-kit/public/fonts/`. Видео не использовалось для определения production-стека.

## Вывод

Core Components 50.37.0 с темой `corp` пригоден как техническая основа. Для точного повторения UI5 нужен отдельный слой композиции и визуальных параметров по кадрам: готового публичного «Alfa Business 5 Shell» в проверенном пакете нет. Готовые кнопки, поля, вкладки, переключатели, теги, селекты и боковые панели использовать можно. Постоянная навигация, карточки кабинета, геометрия страницы и сценарии собираются отдельно.

**Существенная находка:** кроме прежнего `@alfalab/icons-glyph@2.293.1`, lockfile уже содержит **`@alfalab/icons-glyph-26@1.32.0`**. Это набор с именованными вариантами Line/Thinline и размерами 20/24; для совпадения с новым UI его необходимо сравнивать с кадрами в первую очередь. Наличие пакета не доказывает, что весь ролик использует именно эту версию.

## Что именно проверено локально

- `prototype/alf-2026-10-24/web/package.json`, `package-lock.json`, `vite.config.ts`, `src/main.tsx`, `src/index.css`.
- В `prototype/alf-2026-10-24/web` на момент проверки **нет `node_modules`**. Декларации и опубликованный JS проверялись в существующем `prototype/alf/web/node_modules`; версии перечисленных ниже пакетов совпадают с lockfile нового снимка.
- Core **50.37.0**, themes **15.2.1**, vars **11.4.1**, typography **6.0.13**, React/ReactDOM **18.3.1**, glyph **2.293.1**, logotype **2.37.2**. Прямые peer-пакеты: config **1.1.0**, stack-context **1.0.1**.
- Glyph-26 **1.32.0** пришёл транзитивно через picker-button **13.1.7** (`^1.20.0`). При прямом использовании в новом UI-ките его следует объявить прямой фиксированной зависимостью.
- До этого исследования в локальных файлах проекта и зависимостях WOFF/WOFF2/TTF/OTF не было; теперь добавлены три WOFF2 Alfa Interface Sans в UI-кит. `@fontsource-variable/inter@5.3.0` объявлен в новом package.json, но отсутствие нового node_modules не позволяет считать его установленным там.

[Публичный package.json Core50.37.0](https://unpkg.com/@alfalab/core-components@50.37.0/package.json) допускает React 16.9/17/18/19. У отдельных компонентов свои версии и зависимости с `^`; воспроизводимость обеспечивает lockfile, а не один номер umbrella-пакета.

## Реальные импорты и API

Ниже пути ESM, существующие в опубликованном Core50.37.0. Можно использовать обычные пути без `/esm` вместе с Vite alias, приведёнными дальше. Для desktop-эталона явные `Desktop` удобнее responsive-вариантов.

```tsx
import { ButtonDesktop } from '@alfalab/core-components/button/esm/desktop';
import { IconButton } from '@alfalab/core-components/icon-button/esm';
import { InputDesktop } from '@alfalab/core-components/input/esm/desktop';
import { TabsDesktop, Tab } from '@alfalab/core-components/tabs/esm/desktop';
import { Switch } from '@alfalab/core-components/switch/esm';
import { Checkbox } from '@alfalab/core-components/checkbox/esm';
import { TagDesktop } from '@alfalab/core-components/tag/esm/desktop';
import { SelectDesktop } from '@alfalab/core-components/select/esm/desktop';
import { PickerButtonDesktop } from '@alfalab/core-components/picker-button/esm/desktop';
import { Popover } from '@alfalab/core-components/popover/esm';
import { SidePanelDesktop } from '@alfalab/core-components/side-panel/esm/desktop';
import { Typography } from '@alfalab/core-components/typography/esm';
```

| Элемент | Проверенный API и применение |
|---|---|
| Постоянный sidebar | Отдельного Sidebar в umbrella-пакете нет. Собрать `nav` со ссылками/кнопками, иконками, выбранным пунктом, сворачиванием и группами. `NavigationBar` — **шапка**, с title/subtitle, leftAddons/rightAddons/bottomAddons, sticky. `SidePanel` — модальная панель, а не постоянная навигация. |
| Поиск | `InputDesktop`: `value`, `placeholder`, `leftAddons`, `rightAddons`, `clear`, `onClear`, `onChange(event, { value })`. Иконка лупы добавляется в слот. Для выдачи подсказок есть `InputAutocomplete`; общая поисковая логика кабинета остаётся прикладной. |
| Tabs | `TabsDesktop`: `selectedId`, `onChange(event, { selectedId })`, `view='primary'|'secondary'`, `size='xxs'|'xs'|'s'|'m'|'l'|'xl'`, `scrollable`, `keepMounted`. Дочерние `Tab`: `id`, `title`, `disabled`, `rightAddons`. Secondary — теговый вариант, не замена primary с подчёркиванием. |
| Checkbox | `Checkbox`: `checked`, `indeterminate`, `onChange(event, { checked, name })`, `size={20|24}`, `label`, `hint`, `disabled`, `controlPosition='start'|'end'`. Нет отдельного `CheckboxDesktop` в этом entrypoint. |
| Toggle | Имя компонента — `Switch`. `checked`, `onChange(event, { checked, name })`, `size={20|24}`, `label`, `hint`, `controlPosition='start'|'end'`, `disabled`. |
| Tag | `TagDesktop`: `checked`, `onClick(event, { checked, name })`, `size={32|40|48|56|64|72}`, `shape='rounded'|'rectangular'`, `view='outlined'|'filled'|'transparent'|'muted'`, `showClear`, `onClear`. Это интерактивный button; для статуса без действия не добавлять ложное переключение. |
| Button | `ButtonDesktop`: `view='accent'|'primary'|'secondary'|'outlined'|'transparent'|'text'`, числовой `size={32|40|48|56|64|72}`, `leftAddons`, `rightAddons`, `loading`, `disabled`. Высота определяется числовым prop, не старой буквенной шкалой токенов. |
| Dropdown выбора | `SelectDesktop`: `options=[{ key, content, disabled?, value? }]`, `selected`, `multiple`, `showSearch`, `searchProps`; `onChange({ selected, selectedMultiple, initiator, name })` — **без event первым аргументом**. |
| Меню действий | `PickerButtonDesktop`: `options` с возможным `icon`, `view`, `size`, `variant`, `showArrow`, `onChange`. Кастомное меню можно составить через `Popover` (`open`, `anchorElement`, `position`, `offset`, `getPortalContainer`), но клавиатуру и закрытие такого меню надо реализовать явно. |
| Правая панель | `SidePanelDesktop`: обязательный `open`, `onClose(event, reason)`, `placement='left'|'right'`, `size='s'|500`, `hasCloser`. Составные `SidePanelDesktop.Header`, `.Content`, `.Footer`, `.Controls`. Произвольное `size={420}` этот API не допускает; ширину из видео следует задавать обоснованным CSS-переопределением либо своей композицией. |

Типы сверены в каталогах `core-components-{button,input,tabs,switch,tag,select,picker-button,side-panel,popover,navigation-bar}`. Это точнее актуальной ветки master для закреплённой версии 50.37.0.

## Тема corp и Vite / Storybook

```tsx
import '@alfalab/core-components/themes/corp.css';
import './ui5.css';
```

Тема содержит цвета, размеры, радиусы, типографические переменные и переопределения компонентов. Она **не содержит файлы шрифтов**. Подключать её после CSS компонентов, а уточнения UI5 — после темы; дополнительно проверить computed styles в Canvas и собранном Storybook. В Stories с ленивой загрузкой порядок CSS может отличаться: успешная сборка не доказывает правильный каскад.

В новом прототипе уже есть решение для CJS-входов, которые требуют CSS. Эти alias нужно перенести в Vite-конфигурацию UI-кита / `viteFinal`, если выбраны импорты без `/esm`:

```ts
[
  { find: /^@alfalab\/core-components\/([^/]+)$/,
    replacement: '@alfalab/core-components/$1/esm' },
  { find: /^@alfalab\/core-components\/([^/]+)\/(desktop|mobile)$/,
    replacement: '@alfalab/core-components/$1/esm/$2' },
]
```

Готовые CSS пакетов не требуют копирования внутреннего PostCSS-конвейера Core. Не импортировать `src/*.module.css` библиотеки в потребительский проект. Для собственного Storybook использовать `@storybook/react-vite`, одинаковую версию всех пакетов Storybook, CSF stories, общий preview CSS и `layout:'fullscreen'` для оболочки. [Официальная документация React + Vite](https://storybook.js.org/docs/get-started/frameworks/react-vite) подтверждает этот framework. Фактические peerDependencies выбранной версии Storybook и Node надо проверить перед установкой: здесь установка и сборка не выполнялись.

Публичный [Storybook Core](https://core-ds.github.io/core-components/) — справочник компонентов. Его [текущая конфигурация](https://raw.githubusercontent.com/core-ds/core-components/master/.storybook/main.js) использует `@storybook/react-webpack5` и внутренние инструменты monorepo. Это не обязательный сборщик для потребителя и не свидетельство production-стека Альфа-Бизнеса.

## Иконки: старый набор и Glyph-26

Проверенные реальные импорты:

```tsx
import { MagnifierLine24Icon } from '@alfalab/icons-glyph-26/MagnifierLine24Icon';
import { MagnifierLine20Icon } from '@alfalab/icons-glyph-26/MagnifierLine20Icon';
import { HouseLine24Icon } from '@alfalab/icons-glyph-26/HouseLine24Icon';
import { BellLine24Icon } from '@alfalab/icons-glyph-26/BellLine24Icon';
import { GearLine24Icon } from '@alfalab/icons-glyph-26/GearLine24Icon';
import { CrossLine24Icon } from '@alfalab/icons-glyph-26/CrossLine24Icon';
import { ChevronDownLine24Icon } from '@alfalab/icons-glyph-26/ChevronDownLine24Icon';
import { WalletLine24Icon } from '@alfalab/icons-glyph-26/WalletLine24Icon';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';
import { AlfaBankLIcon } from '@alfalab/icons-logotype/AlfaBankLIcon';
```

У Glyph-26 также есть `MagnifierThinline20Icon`, `HouseThinline20Icon`, `GearThinline20Icon`, `WalletThinline20Icon`. Не заменять толщину линий масштабированием старого массивного MIcon. Иконки принимают SVGProps. Для декоративных иконок выставлять `aria-hidden`, доступное имя оставлять у кнопки. Подбирать метафору и начертание по видео; похожее имя пакета само по себе не обеспечивает совпадение.

В `@alfalab/core-components-shared/esm/icon-20-adapter` существует `Icon20Adapter` с prop `icon`; использовать только когда нужен адаптер 20px в компонентный слот. Не добавлять адаптер ко всем 24px иконкам без проверки геометрии. Glyph-26 хранится в [официальном ui-primitives](https://github.com/core-ds/ui-primitives); его локальный package.json указывает MIT и поддержку React18.

## Шрифты: реальные официальные ресурсы найдены

Предыдущий `research/alfa-ui-2026/tokens.md` правильно отделяет font-family от загрузки файла. Новая проверка нашла конкретные пути: официальный [preview-head.html](https://raw.githubusercontent.com/core-ds/core-components/master/.storybook/preview-head.html) предзагружает **Alfa Interface Sans и Styrene UI**, каждое в начертаниях regular/medium/bold. [global.css](https://raw.githubusercontent.com/core-ds/core-components/master/.storybook/public/global.css) задаёт соответствие **400/500/700**, normal.

| Семейство | Файлы в `.storybook/public/fonts/` официального репозитория |
|---|---|
| Alfa Interface Sans | `alfa-interface-sans_regular.woff2`, `alfa-interface-sans_medium.woff2`, `alfa-interface-sans_bold.woff2` |
| Styrene UI | `styrene-ui_regular.woff2`, `styrene-ui_medium.woff2`, `styrene-ui_bold.woff2` |

[Прямой regular Alfa Interface Sans](https://raw.githubusercontent.com/core-ds/core-components/master/.storybook/public/fonts/alfa-interface-sans_regular.woff2). Shell HTTPS оказался недоступен; **все три Alfa Interface Sans успешно получены через официальный GitHub connector**, `fetch_file` с base64. Сохранены:

- `ui-kit/public/fonts/alfa-interface-sans_regular.woff2` — 25 924 байта, вес 400.
- `ui-kit/public/fonts/alfa-interface-sans_medium.woff2` — 26 080 байт, вес 500.
- `ui-kit/public/fonts/alfa-interface-sans_bold.woff2` — 26 588 байт, вес 700.

[Реестр происхождения, git blob SHA и SHA-256](core-fonts.json). Проверены сигнатура `wOF2`, совпадение длины из WOFF2-заголовка с размером файла, SHA-256 и совпадение пересчитанного Git blob SHA с ответом официального репозитория. Все 22 пути импортов из примеров проверены на существование деклараций типов. Встроенные name/cmap-таблицы здесь не разбирались, фактический рендер проверяется в UI-ките. Styrene UI не скачивался.

Подключение:

```css
@font-face {
  font-family: 'Alfa Interface Sans';
  src: url('/fonts/alfa-interface-sans_regular.woff2') format('woff2');
  font-weight: 400;
  font-style: normal;
  font-display: swap;
}
/* Аналогично medium → 500 и bold → 700. */
```

Для static Storybook проверить base URL; `staticDirs:['../public']` должен включать fonts. Не копировать весь официальный `global.css`: там стили оболочки самого Storybook. Файлы получены для локального референсного UI-кита. Публичный репозиторий имеет [MIT LICENSE.md](https://raw.githubusercontent.com/core-ds/core-components/master/LICENSE.md); отдельные условия распространения и метаданные лицензии шрифтов здесь не установлены, автоматически из MIT React-кода не выводятся.

Сейчас `src/index.css` прототипа указывает Alfa Interface Sans первым, затем Inter, но не объявляет `@font-face`. Такое имя не означает фактический фирменный рендер. Corp по умолчанию использует системный `--font-family`; у Typography.Title отдельное поведение: `font='alfasans'|'styrene'|'system'`. Заголовки по умолчанию Styrene, поэтому в UI5 задавать семейство явно. Inter можно использовать как временный fallback с честной пометкой, а не как точное совпадение с роликом.

[Статья команды Альфа-Бизнес от 16.06.2026](https://habr.com/ru/companies/alfa/articles/1048062/) подтверждает появление Alfa Interface Sans и пересборку иконок. Она поддерживает выбор кандидатов для проверки, но не доказывает версию CSS, React, сборщика или пакетов в пользовательском видео.

## Критерий готовности реализации

1. `tsc`, сборка Vite и `build-storybook` завершаются; в Canvas нет ошибок импорта/CSS.
2. Проверены конкретные состояния: поиск/очистка, выбор вкладки, switch, selected tag, dropdown клавиатурой, открытие/закрытие SidePanel и возврат фокуса.
3. Для шрифтов проверены Network, `document.fonts.check` и фактический computed font; отсутствие fallback подтверждено.
4. Полный экран и ключевые элементы визуально сопоставлены с кадрами ролика при одинаковом viewport. Отдельно отмечены восстановленные гипотезы и невидимые в видео состояния.

Этот документ проверяет возможность реализации и точность импортов. Собранный UI-кит, браузерная загрузка шрифтов и pixel-match данным исследованием не подтверждаются; сами три файла шрифтов получены и проверены структурно.
