# Путеводитель по справочнику модов

Справочник [MODS.md](MODS.md) написан на английском. Здесь сказано, на какой
вопрос отвечает каждая его глава, в том порядке, в каком она нужна автору.
Ссылка открывает главу.

Первый раз? Начните с уроков: [Первая карта](FIRST-MAP.ru.md), затем
[Первый мод](FIRST-MOD.ru.md).

## Из чего состоит мод

- [Mod data files](MODS.md#mod-data-files): что такое мод и что происходит, когда
  в нем ошибка.
- [Fixed tree](MODS.md#fixed-tree): как называются папки и файлы мода и где они
  лежат.
- [mod.toml](MODS.md#modtoml): имя, версия, для какой игры мод, от каких модов
  зависит.
- [Settings and scripts](MODS.md#settings-and-scripts) объясняет, как задать
  настройки игрока и прочитать их в скрипте. [Пример](MODS.md#training-example)
  меняет предел навыка и расход маны.
- [Two weapon sets](MODS.md#two-weapon-sets-with-on_weapone): два комплекта
  оружия у героя, кнопки и правило `on_weapon`, которое само берет меч вблизи
  и лук вдали. Готовый мод: [hands](examples/hands/). Комплект помнит сами вещи,
  а не их вид, и живет одну миссию.
- [Load order and the starter's list](MODS.md#load-order-and-the-starters-list): в
  каком порядке загружаются моды и почему стартер отказывает моду.
- [The mods folder, and starting a mod's mission from the starter](MODS.md#the-mods-folder-and-starting-a-mods-mission-from-the-starter):
  где папка модов и как начать миссию мода прямо из стартера.
- [Files a row names](MODS.md#files-a-row-names): как указать картинку, карту или
  текст и как добавить файл в редакторе.
- [Writing text files](MODS.md#writing-text-files): тексты на двух языках, знаки и
  кодировка.
- [Data kinds](MODS.md#data-kinds): какие данные бывают, в каком файле каждые и
  можно ли менять их из двух модов.

## Редактор карт

Редактор открывается пустым. В меню **Файл** можно создать или открыть карту
и мод. **Последние карты** и **Последние моды** показывают недавние файлы.
Если файл пропал, список сообщает об этом при попытке открыть его.
В окне мода (W) выберите карту сами. Уже открытая карта этого мода остаётся
выбранной. При открытии карты панель **Карта** остаётся как была.
Чтобы открыть её, нажмите **Карта** вверху.

Без кисти щелчок по юниту выделяет его. Двойной щелчок или правая кнопка
открывают краткое окно. Нажмите **Применить**, чтобы внести правки в карту.
Кнопка **Подробно** показывает все поля, **Кратко** возвращает краткое окно.

С зажатой Ctrl левая кнопка поворачивает юнита на шаг по часовой стрелке,
правая в обратную сторону. Щелчок с Ctrl по выделенному юниту поворачивает
всех выделенных юнитов. Ctrl+Z отменяет весь поворот.

Направление в подробном окне можно вернуть к случайному. В первой игре
оно занимает байт +0x33 записи юнита, во второй помеченные старшие байты
поля +0x20. Правка всего поля +0x20 может сбросить направление.

- [Map editor](MODS.md#map-editor): все окна, кнопки и страницы редактора,
  сохранение, проверка в игре, публикация.
- [The editor without a window](MODS.md#the-editor-without-a-window): как создать,
  проверить или нарисовать карту одной командой.

## Карта и ее скрипт

- [Extended map scripts (.almx)](MODS.md#extended-map-scripts-almx): когда карте
  мало обычных триггеров и что меняется в файле.
- [Item actions of a trigger](MODS.md#item-actions-of-a-trigger): как дать, забрать
  и проверить предмет.
- [Interactive dialogues](MODS.md#interactive-dialogues): разговор, в котором игрок
  выбирает ответ.
- [Variables](MODS.md#variables): как карта запоминает, что уже случилось.
- [Global variables](MODS.md#global-variables): как одна миссия узнает, что было в
  другой.
- [The map editor](MODS.md#the-map-editor): что из этого делается в окне редактора.
- [Texts inside the map](MODS.md#texts-inside-the-map) и
  [Speakers inside the map](MODS.md#speakers-inside-the-map): как хранить тексты и
  говорящих в самом файле карты.
- [Saves of an extended map](MODS.md#saves-of-an-extended-map): что
  сохранение помнит о такой карте.
- [Looking into a map](MODS.md#looking-into-a-map): как прочитать содержимое карты
  программой `almtool`.

Номера и байты, если вы пишете свою программу:
[узлы скрипта игр](MODS.md#the-numbers-of-the-games-script-nodes),
[узлы Againrom](MODS.md#the-numbers-of-againroms-script-nodes),
[устройство файла карты](MODS.md#the-base-layout-of-a-map),
[запись расширенного скрипта](MODS.md#the-bytes-of-the-script-record-typeid-100).

## Миссии и кампания

- [Missions](MODS.md#missions): как карта становится миссией, все поля строки.
- [Replacing a campaign mission](MODS.md#replacing-a-campaign-mission): как поставить
  свою карту вместо миссии игры.
- [Chains](MODS.md#chains): несколько миссий подряд, без города между ними.
- [Campaign flow](MODS.md#campaign-flow): что открывает победа: миссию, город,
  спутника, деньги.
- [Missions by starting hero](MODS.md#missions-by-starting-hero): разные миссии для
  воина и мага, мужчины и женщины.
- [Guest parties](MODS.md#guest-parties): как сыграть миссию другим отрядом.
- [Character definitions](MODS.md#character-definitions) описывает персонажей
  мода и снаряжение при размещении на карте.
- [Joining at a tavern](MODS.md#joining-at-a-tavern) объясняет, как отложить
  присоединение спутника до разговора в таверне.
- [Row gear](MODS.md#row-gear): как одеть и вооружить персонажа такого отряда.
- [The registry of met characters](MODS.md#the-registry-of-met-characters): что игра
  помнит о персонажах между миссиями.
- [Character adjustments](MODS.md#character-adjustments): как изменить персонажа к
  началу миссии.
- [Mission reports](MODS.md#mission-reports): разговор в городе после победы.
- [The road to a mission](MODS.md#the-road-to-a-mission) и
  [Road colours](MODS.md#road-colours): дорога на карте мира и ее цвет.
  При `briefing-screen = "scroll"` наведите указатель на свиток миссии, чтобы
  прочитать брифинг. Колесо и стрелки вверх и вниз прокручивают текст.
  Щелчок по свитку или Enter запускает переход. Щит отряда виден в начале
  дороги. Во время брифинга и при показе одного крестика щита нет.
  В редакторе нажмите на свиток или кнопку «Начать».
- [Mission abandon](MODS.md#mission-abandon): что остается у игрока, если он ушел из
  миссии.
- [Campaign registries](MODS.md#campaign-registries): как заменить всю кампанию
  своей.

## Предметы

- [Items](MODS.md#items): как изменить предмет игры или добавить свой.
- [Armour and clothing](MODS.md#armour-and-clothing) показывает, как добавить
  одежду поверх доспехов или под них.
- [Wear positions](MODS.md#wear-positions): новые места для одежды. Их носят герой,
  отряд, расставленные на карте люди и враги: защита, вес и магия считаются, вещь
  видна на портрете и падает при смерти. В редакторе вещь выбирают в карточке
  человека. У строки и шаблона отряда одна `shield`: вещь нового места со
  `slot = "shield"` там снимает щит строки без сообщения. Существо носит такую
  вещь только по шаблону отряда, в его карточке этих полей нет.
- [Finished things](MODS.md#finished-things): одна готовая вещь: материал, прибавки,
  заклинание, имя, картинка.
- [Weapon rows](MODS.md#weapon-rows): урон, дальность и другие числа оружия.
- [Treasures](MODS.md#treasures): вещь, которую не надевают: ее находят, отдают и
  продают.
- [Materials on a row](MODS.md#materials-on-a-row): из чего бывает предмет.
- [Item names with magic and bonuses](MODS.md#item-names-with-magic-and-bonuses):
  как назвать в файле вещь с магией и прибавками.
- [Changes of a shipped row](MODS.md#changes-of-a-shipped-row): что можно менять у
  предметов самой игры.
- [How far a number goes](MODS.md#how-far-a-number-goes): самое большое число в
  каждом поле.
- [Two mods on one row](MODS.md#two-mods-on-one-row): что будет, если один предмет
  меняют два мода.
- [Saves](MODS.md#saves): загрузится ли сохранение, если мода нет.

## Заклинания

- [Spell names](MODS.md#spell-names): имена заклинаний для файлов мода. Их же ждет
  поле **Заклинание** у готовой вещи.
- [The Spells page of the mod window](MODS.md#the-spells-page-of-the-mod-window): как
  менять заклинания в редакторе.
- [Spell costs and effects](MODS.md#spell-costs-and-effects) описывает расход маны,
  дальность, радиус, время действия и общие множители.
- [Spell damage columns](MODS.md#spell-damage-columns): наименьший и наибольший урон.
- [Spell formula tables](MODS.md#spell-formula-tables): как урон, время и дальность
  растут с силой и навыком.
- [Spell switch and book positions](MODS.md#spell-switch-and-book-positions): какие
  заклинания есть в книге и на каких местах.
- [Spell pictures](MODS.md#spell-pictures): свои значки и картинки заклинаний.

## Города

- [Towns](MODS.md#towns): как добавить город и что в нем бывает.
- [Tavern rows](MODS.md#tavern-rows): кто сидит в таверне и какую миссию дает.
- [Tavern quests](MODS.md#tavern-quests): миссия мода как задание таверны.
- [Talks with replies](MODS.md#talks-with-replies): разговор с ответами в городе.
- [Report talks](MODS.md#report-talks): разговор, который бывает один раз.
- [Shop and school rows](MODS.md#shop-and-school-rows): миссии, которые дают лавка
  и школа.
- [Inn rows](MODS.md#inn-rows): постоялый двор второй игры.
- [Offer rows that wait on a global](MODS.md#offer-rows-that-wait-on-a-global): как
  показать предложение только при условии.
- [Town description format](MODS.md#town-description-format): как нарисовать свой
  город.

## Существа, облик, постройки, земля

- [Creatures](MODS.md#creatures): свое существо и его числа.
- [Creatures of the other game](MODS.md#creatures-of-the-other-game): как взять
  существо из другой игры или сразу весь набор ее существ.
- [Speakers](MODS.md#speakers): имя и портрет того, кто говорит; как взять
  говорящего из другой игры (папка другой игры, `second-game`).
- [Dolls](MODS.md#dolls): фигура персонажа на странице вещей; как взять куклу из
  другой игры.
- [Body sheets](MODS.md#body-sheets): как герой выглядит на карте.
- [Weapon bodies](MODS.md#weapon-bodies): как выглядит герой с этим оружием.
- [Structures](MODS.md#structures): свои постройки.
- [Objects](MODS.md#objects): свои деревья и украшения.
- [New terrain tiles](MODS.md#new-terrain-tiles): своя земля и вода, переходы между
  ними.

## Экраны, документы, файлы игры

- [Screens](MODS.md#screens): своя страница текста и строка меню.
- [Document registers](MODS.md#document-registers): книга или папка с записями,
  которые открываются по ходу игры.
- [Install files](MODS.md#install-files): как заменить картинку, звук или текст
  игры.

## Окна и кнопки

Откройте распакованный мод в редакторе и выберите **Скрипты мода**. Выберите
файл для правки. **Новый пример (API 2)** создает `main.star` с примером
[«Охота»](MODS.md#buttons-and-windows) и ставит в манифесте API 2. Отмена
возвращает оба файла. Если главный скрипт уже есть, **Пример в новом файле**
добавляет `hunt.star` под свободным именем. Главный скрипт и версия API остаются
прежними. Перенесите нужные строки в главный скрипт. При копировании, вырезании
и вставке сохраняются отступы табуляцией.

**Проверить** загружает черновики скриптов, манифеста и настроек тем же способом,
что и `-check`, с обязательными модами и настройками по умолчанию. Из модулей
выполняются только подключенные из главного скрипта. Нажмите на ошибку этого мода,
чтобы перейти к строке. Ошибки обязательных модов остаются в отчете.
**Просмотр** показывает окна по очереди. В примере семь
убийств, а для окон с героем есть пробный герой. Кнопки на картинке не действуют,
запись отключена. Оба отчета предупреждают, когда используют текст из редактора,
который отличается от файла на диске.

**Сохранить мод** (Ctrl+Alt+S) работает без карты и принимает скрипты с ошибками.
Если скрипт менялся только в другой программе, сохранение мода и отмена правки
названия сохранят эти изменения. Если скрипт правили в обеих программах,
редактор оставит рядом копию внешней версии и укажет ее имя.

Страницы и кнопки пишутся в `main.star`, в манифесте нужен `api = 2`.
`ui.entry(место, подпись, функция, hero=None, key=False)` добавляет кнопку.

| Место | Где искать |
|---|---|
| `main`, `game`, `settings` | Главное меню, меню игры, настройки |
| `panel`, `hero`, `inventory`, `book` | Панель команд, карточка героя, вещи, книга |
| `town` | Площадь в обеих играх |
| `shop` | Лавка в обеих играх |
| `tavern` | Таверна или постоялый двор, в том числе на карте миссии |
| `school` | Школа в первой игре |
| `world` | Карта мира в обеих играх |

В последних пяти местах нажмите Alt+M или кнопку справа внизу за краем
рисунка. Вместо длинной подписи на кнопке будет «Моды» без подсказки.
Если справа мало места, как при 640×480, 800×600 и 1024×768, кнопки нет.
Alt+M открывает список модов для этого места. Только на площади эти окна
доступны и через меню города. В остальных четырех местах Escape возвращает
назад. На карте мира можно нажать Alt перед M без риска начать миссию,
отправиться в путь или пропустить дорогу.
На площади [practice](examples/practice/) показывает оба процента обучения.
Функцию окна миссии можно указать и для города, например
`ui.entry("town", "Охота", hunt)`.

В городе и на карте мира окно с `hero="any"`, `"fighter"` или `"mage"`
показывает героя, с которым игрок начал кампанию. Данные героя, его вещи
и книга доступны только для чтения. Изменения настроек действуют сразу,
сохраняются с кампанией и переходят в следующую миссию.

В лавке и на постоялом дворе на карте миссии каждый игрок видит в окне
своего первого главного героя. Общие настройки меняет только ведущий. Пока игра ждет
сетевого хода, окно скрыто и открыть его нельзя. Если остаться в той же
комнате, окно вернется с набранным текстом. При выходе оно закрывается.

Выбрать другого героя в этих окнах нельзя. Если герой не подходит, игра
скажет, кто нужен. Строки комплектов оружия скрыты, а `ui.swap()` и
`ui.take()` ничего не делают. Это касается и лавок, и постоялых дворов
на карте миссии.

`key=True` доступен для `game`, `panel`, `hero`, `inventory` и `book`.

`ui.hud(функция)` дает строку на карте. Подпись на двух языках:
`tr("Hunt", "Охота")`. В миссии с `hero="any"`, `"fighter"` или `"mage"` окно
открывается для одного выбранного своего героя.

Функция окна получает `v`: `v.hero`, `v.settings`, `v.kills`,
`v.local`, `v.items` (надетое по местам, затем сумка по порядку; поля
`name`, `count`, `worn`) и `v.book` (известные заклинания по порядку
книги; поля `id`, `name`).

| Вызов | Что на экране |
|---|---|
| `ui.window(заголовок, *строки)` | Окно с заголовком и выходом |
| `ui.row(*элементы)` | Элементы в ряд. Кому не хватает места, тот переходит ниже. Ряд внутри ряда занимает одно место и встает столбцом |
| `ui.text`, `ui.heading`, `ui.value`, `ui.progress`, `ui.picture` | Абзац, заголовок, подпись с числом, полоса, картинка |
| `ui.button`, `ui.list`, `ui.tabs`, `ui.page` | Кнопка, список, вкладки |
| `ui.check`, `ui.slider`, `ui.number` | Живая настройка: галочка, ползунок, ввод числа с `-` и `+` |
| `ui.select(ключ, подписи)`, `ui.radio(ключ, подписи)` | Выбор из списка стрелками или кнопками выбора (не больше 10) |
| `ui.field(id, подпись)` | Строка до 64 знаков. Текст сохраняется в `v.local` по Enter или при уходе из поля. Правила игры не меняются |
| `ui.item(v.items[0])`, `ui.spell(v.book[0])`, `ui.hero(v.hero)` | Ячейка вещи, значок заклинания, портрет героя |
| `ui.tip(элемент, подсказка)` | Подсказка под мышью и при выборе с клавиатуры |

`ui.window`, `ui.row` и `ui.page` принимают и список элементов вместо
одного и пропускают `None`. Записи `*список` нет.

Тело окна прокручивается. Что не помещается — портрет, ряд ячеек, группа
кнопок выбора — обрезается по краю и не закрывает выход. Портрет не выше
тела окна.

Tab и Shift+Tab обходят элементы, закрывают открытый список и
прокручивают к следующему. Стрелки двигают и выбирают, Enter нажимает или
подтверждает, Space ставит галочку. Escape и правая кнопка сначала
закрывают открытый список или возвращают прежнее значение поля, потом
закрывают окно.

Поле держит фокус до щелчка или Tab и не теряет его, когда строки выше
меняются. Текст `ui.field` и целое число в допустимых границах принимаются
по Enter, при уходе из поля и по кнопке закрытия окна. Кнопка получает
последний текст в `p.view.local`. Кнопки `-` и `+` считают от числа в поле.
При ошибке окно показывает границы и оставляет фокус в поле, пока игрок
не исправит или не отменит ввод. Диалог и исход миссии прячут окно на карте
и возвращают его после себя. На карте миссии кнопка, которой нет места,
попадает в список «Моды» игрового меню. Если длинную подпись заменило
слово «Моды», наведите указатель на кнопку карты миссии, чтобы прочитать ее целиком.

### Пример: карточка героя

Скопируйте [card](examples/card/) в `mods/card/`. Окно показывает
портрет, надетые вещи, сумку и книгу героя и две его настройки:
показывать ли сумку и при каком здоровье строка на карте предупреждает.

`mod.toml`

```toml
id = "card"
title = "Hero card"
version = "1.0"
api = 2
```

`settings.toml`

```toml
[pack]
scope = "hero"
type = "choice"
choices = ["show", "hide"]
label = { en = "Pack", ru = "Сумка" }
default = "show"

[low]
scope = "hero"
type = "int"
label = { en = "Warn below health (%)", ru = "Предупредить при здоровье ниже (%)" }
min = 0
max = 100
default = 35
```

`main.star`

```python
title = tr("Hero card", "Карточка героя")

def card(v):
    worn = [ui.item(i) for i in v.items if i.worn]
    pack = [ui.item(i) for i in v.items if not i.worn]
    book = [ui.spell(s) for s in v.book]
    shown = pack and v.settings.pack == "show"
    return ui.window(title,
        ui.row(ui.hero(v.hero),
               ui.row(ui.number("low"),
                      ui.row(worn),
                      ui.row(book),
                      ui.radio("pack", [tr("Show", "Показывать"), tr("Hide", "Скрыть")]),
                      ui.row(pack) if shown else None)))

def warning(v):
    h = v.hero
    if h and h.hp * 100 < h.max_hp * v.settings.low:
        return ui.value(tr("Low health", "Мало здоровья"), h.hp)

ui.entry("panel", title, card, hero="any", key=True)
ui.hud(warning)
```

## Вторая игра

- [What works only in the first game](MODS.md#what-works-only-in-the-first-game): что
  во второй игре не работает.
- [Missions in the second game](MODS.md#missions-in-the-second-game): миссия на карте
  мира и в городе.

## Заклинание по правилу скрипта

[Choose a spell with `on_cast(e)`](MODS.md#choose-a-spell-with-on_caste):
когда игра спрашивает мод, какое заклинание взять свободному магу.

Список `e.attacks` говорит, что даст каждая атака, еще до траты маны. Для
каждой атаки и цели в нем есть запись: сначала прицел в самого врага, потом,
если можно, на землю перед идущим врагом.

| Поле | Что в нем |
|---|---|
| `x.spell`, `x.target` | Номер заклинания и номер цели на карте |
| `x.cost`, `x.level`, `x.hp` | Цена в мане, умение мага в этой школе, здоровье цели |
| `x.damage` | Сколько здоровья первый удар отнимет у видимых врагов, суммой; у каждого не больше, чем есть |
| `x.friends` | Сколько своих и союзников, включая мага, накроет область. В первой игре 0: такой прицел не предлагается |
| `x.lead` | 1, если это прицел на землю с упреждением |
| `x.overlap` | 1, если заклинание пересекает уже лежащую видимую область с уроном |
| `x.pick` | Верните это, чтобы применить эту запись |
| `e.heal_cost` | Цена самого дешевого лечения, которое маг применяет сам; 0, если такого нет |

Урон считается так, как посчитала бы сама игра при средних бросках и нынешней
защите целей. Первый удар это взрыв, первая волна расходящегося заклинания
или первый миг облака или стены, со всеми укусами этого мига: Poison Cloud
в первой игре кусает тогда дважды, во второй один раз. Дальнейшие миги не
считаются. Заклинания, падающие в
случайные клетки (Meteor Storm), в `e.attacks` не попадают. Чтение списка
ничего в игре не меняет.

Прицел на землю учитывает поворот и замах мага, полет и задержку перед первым
ударом облака, стены или расходящегося заклинания. Стену или область шириной
в клетку от центра идущий обходит, поэтому такого прицела нет, если он дошел
бы до нее только после шага, в котором она появится. Для Wall of Fire у
быстрого врага его часто нет.

Решение скрипта ограничено 49 152 шагами. `tutor` тратит около 115 шагов на
запись, прошедшую отбор, и гораздо меньше на отброшенную: в предел входит
около 420 записей, даже если проходят все. На книгах заклинаний обеих игр
против 20 врагов получается от 280 записей (стоят) до 403 (идут), это
16 000-25 000 шагов и около 1 мс; 400 записей, проходящих все, берут 46 500
шагов и 2 мс. Еще 1-3 мс уходит на список и прогноз. Если предел превышен,
мод в этот раз пропускается целиком, в отчете строка об ошибке.

### Пример целиком: тренировка школ

Мод [tutor](examples/tutor/). Из атак, дающих не меньше заданной доли
лучшего урона, маг берет ту школу, которую знает хуже, и самого слабого
врага. В первой игре прицел по своим не предлагается вовсе. Во второй их
бережет только ползунок риска: при 0 (так он стоит сначала) маг не берет
прицел, накрывающий своих сейчас, при 1 и больше может задеть столько.
Настройки лежат на двух вкладках за кнопкой в книге мага.

`mods/tutor/mod.toml`

```toml
id = "tutor"
title = "School practice"
version = "1.0"
api = 2
```

`mods/tutor/main.star`

```python
def on_cast(e):
    a = e.settings
    mana = e.hero.mana - (e.heal_cost if a.heal else a.reserve)
    risk = a.risk
    lead = a.lead
    zones = a.zones
    ok = [x for x in e.attacks if x.damage and x.cost <= mana and x.friends <= risk and (lead or not x.lead) and (zones or not x.overlap)]
    if not ok:
        return
    floor = max([x.damage for x in ok]) * (100 - a.loss)
    # One number orders by the weaker school, then the weaker victim, then damage.
    school = 1000000000000 if a.train else 0
    victim = 1000000 if a.weak else 0
    top = None
    for x in ok:
        if x.damage * 100 >= floor:
            rank = x.damage - x.level * school - x.hp * victim
            if top == None or rank > top:
                top = rank
                best = x
    return best.pick

title = tr("Mage tactics", "Тактика мага")

def tactics(v):
    return ui.window(title,
        ui.tabs("plan",
            ui.page(title, ui.check("train"), ui.check("weak"), ui.check("lead"),
                ui.check("zones"), ui.check("heal"), ui.slider("reserve")),
            ui.page(tr("Risk limits", "Пределы риска"),
                ui.text(tr("The first game never aims at your own; risk is for the second.", "В первой игре по своим не бьет; риск нужен во второй.")),
                ui.slider("risk"), ui.slider("loss"))),
        ui.button("reset", tr("Reset", "Сброс")))

def on_press(p):
    if p.id == "reset":
        return ui.reset()

ui.entry("book", title, tactics, hero = "mage", key = True)
```

`mods/tutor/settings.toml`

```toml
[train]
scope = "hero"
type = "bool"
label = { en = "Train the weaker school", ru = "Тренировать слабую школу" }
default = true

[loss]
scope = "hero"
type = "int"
label = { en = "Damage loss (%)", ru = "Допуск потери урона (%)" }
min = 0
max = 100
default = 50

[weak]
scope = "hero"
type = "bool"
label = { en = "Finish the weakest", ru = "Добивать слабейшего" }
default = true

[risk]
scope = "hero"
type = "int"
label = { en = "Allies exposed at most", ru = "Риск для своих, чел." }
min = 0
max = 4
default = 0

[lead]
scope = "hero"
type = "bool"
label = { en = "Allow leading", ru = "Упреждение" }
default = true

[zones]
scope = "hero"
type = "bool"
label = { en = "Allow overlapping areas", ru = "Сочетание зон" }
default = true

[heal]
scope = "hero"
type = "bool"
label = { en = "Reserve one heal", ru = "Запас на одно лечение" }
default = true

[reserve]
scope = "hero"
type = "int"
label = { en = "Otherwise keep mana", ru = "Иначе оставить маны" }
min = 0
max = 500
default = 12
```

## Проверить и отдать

- [Packed mods](MODS.md#packed-mods): один файл `mod-<id>.res`, его место и его
  проверка.
- [Base dump](MODS.md#base-dump): как выписать числа самой игры и начать с них.
- [Headless runs](MODS.md#headless-runs): как проверить мод без окна игры;
  [пример с городом](MODS.md#example-a-mods-town).
