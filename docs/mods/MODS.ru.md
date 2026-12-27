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

## Вторая игра

- [What works only in the first game](MODS.md#what-works-only-in-the-first-game): что
  во второй игре не работает.
- [Missions in the second game](MODS.md#missions-in-the-second-game): миссия на карте
  мира и в городе.

## Проверить и отдать

- [Packed mods](MODS.md#packed-mods): один файл `mod-<id>.res`, его место и его
  проверка.
- [Base dump](MODS.md#base-dump): как выписать числа самой игры и начать с них.
- [Headless runs](MODS.md#headless-runs): как проверить мод без окна игры;
  [пример с городом](MODS.md#example-a-mods-town).
