package main

import (
	"errors"
	"fmt"

	"againrom/pkg/locale"
)

// captionID names one caption the starter itself prints in its window.
type captionID string

// Every caption of the starter, in the order the window shows them. Mod
// setting labels are the mod's own and are not here.
const (
	cWindowTitle  captionID = "window-title"
	cTitle        captionID = "title"
	cLaunches     captionID = "launches"
	cSettingsFile captionID = "settings-file"
	cUnknown      captionID = "unknown"
	cText         captionID = "text"

	cHeadBase        captionID = "head-base"
	cHeadMods        captionID = "head-mods"
	cHeadParams      captionID = "head-params"
	cHeadAdvanced    captionID = "head-advanced"
	cHeadStarter     captionID = "head-starter"
	cHeadModSettings captionID = "head-mod-settings"

	cBaseOK             captionID = "base-ok"
	cBaseBad            captionID = "base-bad"
	cNoBase             captionID = "no-base"
	cAddPath            captionID = "add-path"
	cAdd                captionID = "add"
	cBrowse             captionID = "browse"
	cChooseBaseFolder   captionID = "choose-base-folder"
	cFolderDialogFailed captionID = "folder-dialog-failed"
	cChooseModsFolder   captionID = "choose-mods-folder"
	cModsDialogFailed   captionID = "mods-dialog-failed"
	cRemove             captionID = "remove"
	cFolder             captionID = "folder"
	cRescan             captionID = "rescan"
	cModsDefault        captionID = "mods-default"
	cModsReadError      captionID = "mods-read-error"
	cNoMods             captionID = "no-mods"
	cTickHint           captionID = "tick-hint"
	cTickHintPlain      captionID = "tick-hint-plain"
	cModsFound          captionID = "mods-found"
	cRefusedAPI         captionID = "refused-api"
	cRefusedBase        captionID = "refused-base"
	cRefusedConflict    captionID = "refused-conflict"
	cRefusedMissing     captionID = "refused-missing"
	cRefusedVersion     captionID = "refused-version"
	cRefusedUnreadable  captionID = "refused-unreadable"
	cRefusedCycle       captionID = "refused-cycle"
	cRefusedUnusable    captionID = "refused-unusable"

	cSound                  captionID = "sound"
	cVolume                 captionID = "volume"
	cMovies                 captionID = "movies"
	cMissionMovies          captionID = "mission-movies"
	cMarkers                captionID = "markers"
	cSavesFolder            captionID = "saves-folder"
	cWindowed               captionID = "windowed"
	cCursorInWindow         captionID = "cursor-in-window"
	cMissionNumber          captionID = "mission-number"
	cMapPicker              captionID = "map-picker"
	cChicken                captionID = "chicken"
	cSmoothRegen            captionID = "smooth-regen"
	cSkill                  captionID = "skill"
	cShopStockMultiplier    captionID = "shop-stock-multiplier"
	cBadShopStockMultiplier captionID = "bad-shop-stock-multiplier"
	cExtraArgs              captionID = "extra-args"
	cCloseAfterPlay         captionID = "close-after-play"
	cGameProgram            captionID = "game-program"
	cLoadUnmarked           captionID = "load-unmarked"
	cOn                     captionID = "on"
	cOff                    captionID = "off"
	cValueDefault           captionID = "value-default"
	cValueNormal            captionID = "value-normal"
	cWindowFilter           captionID = "window-filter"
	cValueCatmullRom        captionID = "value-catmull-rom"
	cValueMitchell          captionID = "value-mitchell"
	cValueBlade             captionID = "value-blade"
	cValueAxe               captionID = "value-axe"
	cValueBludgeon          captionID = "value-bludgeon"
	cValuePike              captionID = "value-pike"
	cValueShooting          captionID = "value-shooting"

	cSelectMod      captionID = "select-mod"
	cModState       captionID = "mod-state"
	cModNotEnabled  captionID = "mod-not-enabled"
	cModEnabled     captionID = "mod-enabled"
	cSettingsToml   captionID = "settings-toml"
	cNoModSettings  captionID = "no-mod-settings"
	cDefaults       captionID = "defaults"
	cSettingsInView captionID = "settings-in-view"

	cHeadMissions     captionID = "head-missions"
	cStartMission     captionID = "start-mission"
	cMissionsDisabled captionID = "missions-disabled"
	cNoMissions       captionID = "no-missions"
	cMissionByName    captionID = "mission-by-name"
	cMissionsToml     captionID = "missions-toml"
	cSelectMission    captionID = "select-mission"

	cPlay         captionID = "play"
	cCheck        captionID = "check"
	cSaveSettings captionID = "save-settings"
	cMapEditor    captionID = "map-editor"
	cSettings     captionID = "settings"
	cAbout        captionID = "about"
	cClose        captionID = "close"

	cFrontPage      captionID = "front-page"
	cGameFolders    captionID = "game-folders"
	cNameFirst      captionID = "name-first"
	cNameSecond     captionID = "name-second"
	cFrontMods      captionID = "front-mods"
	cFrontEditor    captionID = "front-editor"
	cFrontExit      captionID = "front-exit"
	cFrontBack      captionID = "front-back"
	cWhichEditor    captionID = "which-editor"
	cNameGame       captionID = "name-game"
	cFoundGame      captionID = "found-game"
	cClickTake      captionID = "click-take"
	cClickName      captionID = "click-name"
	cNameTheFolder  captionID = "name-the-folder"
	cHintPlain      captionID = "hint-plain"
	cHintMods       captionID = "hint-mods"
	cHintEditor     captionID = "hint-editor"
	cHintRefused    captionID = "hint-refused"
	cFolderOther    captionID = "folder-other"
	cFrontTitle     captionID = "front-title"
	cFolderTaken    captionID = "folder-taken"
	cFolderNotTaken captionID = "folder-not-taken"
	cNoFiles        captionID = "no-files"
	cMixedShort     captionID = "mixed-short"
	cSameNames      captionID = "same-names"
	cCannotRead     captionID = "cannot-read"
	cBaseDemo       captionID = "base-demo"
	cBaseFirstEN    captionID = "base-first-en"
	cBaseFirstRU    captionID = "base-first-ru"
	cBaseSecondEN   captionID = "base-second-en"
	cBaseSecondRU   captionID = "base-second-ru"
	cBaseFirst      captionID = "base-first"
	cBaseSecond     captionID = "base-second"
	cBuildExact     captionID = "build-exact"
	cBuildLike      captionID = "build-like"
	cBuildUnknown   captionID = "build-unknown"
	cDemoMissions   captionID = "demo-missions"
	cDemoLacks      captionID = "demo-lacks"
	cStarterLang    captionID = "starter-language"
	cLangName       captionID = "language-name"
	cLangMark       captionID = "language-mark"

	cReadSettingsFailed captionID = "read-settings-failed"
	cSettingsLine       captionID = "settings-line"
	cFolderNotWritable  captionID = "folder-not-writable"
	cModNoFolder        captionID = "mod-no-folder"
	cModError           captionID = "mod-error"
	cModFolderMissing   captionID = "mod-folder-missing"
	cProblemMissing     captionID = "problem-folder-missing"
	cModCannotEnable    captionID = "mod-cannot-enable"
	cTypeFolder         captionID = "type-folder"
	cNotFolder          captionID = "not-folder"
	cAdded              captionID = "added"
	cAddedNotInstall    captionID = "added-not-install"
	cSaveFailed         captionID = "save-failed"
	cSaved              captionID = "saved"
	cNoBaseSelected     captionID = "no-base-selected"
	cBaseNotInstall     captionID = "base-not-install"
	cModUnusable        captionID = "mod-unusable"
	cGameNotFound       captionID = "game-not-found"
	cCannotPlay         captionID = "cannot-play"
	cCannotStart        captionID = "cannot-start"
	cStarted            captionID = "started"
	cGameFailed         captionID = "game-failed"
	cCrashReport        captionID = "crash-report"
	cOpenFolder         captionID = "open-folder"
	cCannotCheck        captionID = "cannot-check"
	cRunningCheck       captionID = "running-check"
	cEditorNotFound     captionID = "editor-not-found"
	cCannotOpenEditor   captionID = "cannot-open-editor"
	cCheckingEditor     captionID = "checking-editor"
	cEditorCannotOpen   captionID = "editor-cannot-open"
	cCheckFailed        captionID = "check-failed"
	cCheckPassed        captionID = "check-passed"

	cUnrecognised  captionID = "unrecognised-build"
	cHasLimits     captionID = "has-limits"
	cInstallOf     captionID = "install-of"
	cNoCharGen     captionID = "no-chargen"
	cBadVolume     captionID = "bad-volume"
	cPickerMission captionID = "picker-mission"
	cBadMission    captionID = "bad-mission"
	cExtraQuote    captionID = "extra-quote"
	cExtraMode     captionID = "extra-mode"

	cBaseGone       captionID = "base-gone"
	cBaseError      captionID = "base-error"
	cFolderGone     captionID = "folder-gone"
	cFolderGoneDo   captionID = "folder-gone-do"
	cNotGame        captionID = "not-game"
	cNotGameDo      captionID = "not-game-do"
	cNotGameCopy    captionID = "not-game-copy"
	cIncomplete     captionID = "incomplete"
	cIncompleteDo   captionID = "incomplete-do"
	cUnreadable     captionID = "unreadable"
	cUnreadableDo   captionID = "unreadable-do"
	cOtherGame      captionID = "other-game"
	cOtherGameDo    captionID = "other-game-do"
	cDamaged        captionID = "damaged"
	cDamagedDo      captionID = "damaged-do"
	cUntested       captionID = "untested"
	cStartedUntried captionID = "started-untested"

	cAboutHead       captionID = "about-head"
	cAboutVersions   captionID = "about-versions"
	cAboutEngine     captionID = "about-engine"
	cAboutNotMade    captionID = "about-not-made"
	cAboutLicence    captionID = "about-licence"
	cAboutRepository captionID = "about-repository"
	cAboutProblems   captionID = "about-problems"
	cAboutProfile    captionID = "about-profile"
	cAboutSaves      captionID = "about-saves"
	cAboutComponents captionID = "about-components"
	cAboutTexts      captionID = "about-texts"
	cAboutNoNotices  captionID = "about-no-notices"
)

// captionRow is one caption in every language the starter has it in. source
// names the installed game text a Russian word was taken from (file and the
// English entry it translates), or is empty when the word is the starter's own.
type captionRow struct {
	id     captionID
	by     map[string]string
	source string
}

// row is a caption: a text per locale.All() language in order, then the source.
func row(id captionID, textsThenSource ...string) captionRow {
	langs := locale.All()
	if len(textsThenSource) != len(langs)+1 {
		panic(fmt.Sprintf("starter: caption %s has %d strings for %d languages and a source", id, len(textsThenSource), len(langs)))
	}
	by := make(map[string]string, len(langs))
	for i, l := range langs {
		by[l.Code] = textsThenSource[i]
	}
	return captionRow{id: id, by: by, source: textsThenSource[len(langs)]}
}

// captionRows is the one caption table. A format caption keeps the same verbs
// in the same order in every language.
var captionRows = []captionRow{
	row(cWindowTitle, "Againrom starter %s", "Стартер Againrom %s", ""),
	row(cTitle, "Starter %s (%s)", "Стартер %s (%s)", ""),
	row(cLaunches, "launches againrom %s", "запускает againrom %s", ""),
	row(cSettingsFile, "settings: %s", "установки: %s", "dialogs.txt: Reset settings"),
	row(cUnknown, "unknown", "неизвестно", ""),
	row(cText, "%s", "%s", ""),

	row(cHeadBase, "Base game", "Основная игра", ""),
	row(cHeadMods, "Mods", "Моды", ""),
	row(cHeadParams, "Parameters", "Параметры", "dialogs.txt: Modem Settings"),
	row(cHeadAdvanced, "Advanced", "Дополнительно", ""),
	row(cHeadStarter, "Starter", "Стартер", ""),
	row(cHeadModSettings, "Mod settings", "Установки мода", "dialogs.txt: Reset settings"),

	row(cBaseOK, "%s  %s  OK %s", "%s  %s  OK %s", ""),
	row(cBaseBad, "%s  %s  not an install, missing %s", "%s  %s  не копия игры, нет файлов: %s", ""),
	row(cNoBase, "No base game yet. Type or paste a folder below.", "Игры пока нет. Введите или вставьте папку ниже.", ""),
	row(cAddPath, "Add path:", "Путь:", ""),
	row(cAdd, "Add", "Внести", ""),
	row(cBrowse, "Browse", "Обзор", ""),
	row(cChooseBaseFolder, "Choose the base game folder", "Выберите папку основной игры", ""),
	row(cFolderDialogFailed, "folder dialog unavailable: %v; type or paste the folder in Add path", "выбор папки недоступен: %v; введите или вставьте папку в поле пути", ""),
	row(cChooseModsFolder, "Choose the mods folder", "Выберите папку модов", ""),
	row(cModsDialogFailed, "folder dialog unavailable: %v; type or paste the mods folder in Folder and press Enter", "выбор папки недоступен: %v; введите или вставьте папку модов в поле Папка и нажмите Enter", ""),
	row(cRemove, "Remove", "Удалить", "dialogs.txt: Delete"),
	row(cFolder, "Folder:", "Папка:", ""),
	row(cRescan, "Rescan", "Обновить", ""),
	row(cModsDefault, "(empty: %s)", "(пусто: %s)", ""),
	row(cModsReadError, "cannot read the mods folder: %s", "не удалось прочитать папку модов: %s", ""),
	row(cNoMods, "No mods found.", "Модов не найдено.", ""),
	row(cTickHintPlain, "Tick to enable.", "Отметьте мод, чтобы включить.", ""),
	row(cTickHint, "Tick to enable. Enabled mods load in the order shown.", "Отметьте мод, чтобы включить. Включенные моды загружаются в показанном порядке.", ""),

	row(cModsFound, "%d mod folder(s) found in %s", "Найдено папок с модами: %d, в %s", ""),
	row(cRefusedAPI, "written for mod api %d, this game runs api %d", "написан для api модов %d, игра поддерживает api %d", ""),
	row(cRefusedBase, "does not fit the base %s", "не подходит к игре %s", ""),
	row(cRefusedConflict, "conflicts with %s", "несовместим с %s", ""),
	row(cRefusedMissing, "needs %s, which is not enabled", "нужен %s, он не включен", ""),
	row(cRefusedVersion, "needs %s, version %s is enabled", "нужен %s, включена версия %s", ""),
	row(cRefusedUnreadable, "cannot check the requirement %q", "не удалось проверить требование %q", ""),
	row(cRefusedUnusable, "needs %s, which cannot be used", "нужен %s, он непригоден", ""),
	row(cRefusedCycle, "in a load order cycle with %s", "в цикле порядка загрузки с %s", ""),

	row(cSound, "Sound", "Звук", ""),
	row(cVolume, "Volume 0-100", "Громкость 0-100", "dialogs.txt: Music volume"),
	row(cMovies, "Movies", "Видеоролики", "dialogs.txt: View Cutscenes"),
	row(cMissionMovies, "Mission movies", "Видеоролики миссий", "dialogs.txt: View Cutscenes; main.txt: Mission Completed"),
	row(cMarkers, "Markers", "Метки", ""),
	row(cSavesFolder, "Saves folder", "Папка сохранений", "dialogs.txt: Saved Games"),
	row(cWindowed, "In a window", "В окне", ""),
	row(cCursorInWindow, "Keep the mouse in the game window", "Держать мышь в окне игры", ""),
	row(cMissionNumber, "Mission number", "Номер миссии", "dialogs.txt: Enter Number & Name; main.txt: Mission Completed"),
	row(cMapPicker, "Map picker", "Выбор карты", "dialogs.txt: Select map to play"),
	row(cChicken, "#Chicken each mission", "#Chicken за миссию", ""),
	row(cSmoothRegen, "Smooth regeneration", "Плавная регенерация", ""),
	row(cSkill, "Skill", "Навык", "main.txt: Skills"),
	row(cShopStockMultiplier, "Shop stock multiplier (%d..%d)", "Множитель товаров (%d..%d)", ""),
	row(cBadShopStockMultiplier, "shop stock multiplier %q must be a whole number from %d to %d", "множитель товаров %q должен быть целым числом от %d до %d", ""),
	row(cExtraArgs, "Extra arguments", "Доп. аргументы", ""),
	row(cCloseAfterPlay, "Close after Play", "Закрыть после запуска", "main.txt: Close"),
	row(cGameProgram, "Game program", "Программа игры", ""),
	row(cLoadUnmarked, "Load unmarked saves", "Сохранения без метки", ""),
	row(cOn, "on", "Вкл", "dialogs.txt: On"),
	row(cOff, "off", "Выкл", "dialogs.txt: Off"),
	row(cValueDefault, "default", "по умолчанию", ""),
	row(cValueNormal, "normal", "обычное", ""),
	row(cWindowFilter, "Window picture filter", "Фильтр картинки в окне", ""),
	row(cValueCatmullRom, "Catmull-Rom (sharper)", "Catmull-Rom (резче)", ""),
	row(cValueMitchell, "Mitchell-Netravali (softer)", "Mitchell-Netravali (мягче)", ""),
	row(cValueBlade, "blades", "мечи", ""),
	row(cValueAxe, "axes", "топоры", ""),
	row(cValueBludgeon, "bludgeons", "дубины", ""),
	row(cValuePike, "pikes", "копья", ""),
	row(cValueShooting, "shooting", "стрельба", ""),

	row(cSelectMod, "Select a mod in the list to edit its settings.", "Выберите мод в списке, чтобы изменить его установки.", ""),
	row(cModState, "%s (%s)", "%s (%s)", ""),
	row(cModNotEnabled, "not enabled", "не включен", ""),
	row(cModEnabled, "enabled", "включен", ""),
	row(cSettingsToml, "settings.toml: %s", "settings.toml: %s", ""),
	row(cNoModSettings, "This mod has no settings.", "У этого мода нет установок.", ""),
	row(cDefaults, "Defaults", "Сбросить", "dialogs.txt: Reset settings"),
	row(cSettingsInView, "%d-%d of %d, the wheel scrolls", "%d-%d из %d, листает колесо", ""),

	row(cHeadMissions, "Missions", "Миссии", ""),
	row(cStartMission, "Start mission", "Начать миссию", ""),
	row(cMissionsDisabled, "Tick the mod to list and start its missions.", "Отметьте мод, чтобы увидеть и начать его миссии.", ""),
	row(cNoMissions, "This mod has no missions.", "У этого мода нет миссий.", ""),
	row(cMissionByName, "replaced by the map %s", "заменена картой %s", ""),
	row(cMissionsToml, "missions.toml: %s", "missions.toml: %s", ""),
	row(cSelectMission, "select a mission in the list first", "сначала выберите миссию в списке", ""),

	row(cPlay, "Play", "Играть", ""),
	row(cCheck, "Check", "Проверить", ""),
	row(cSaveSettings, "Save settings", "Сохранить установки", "dialogs.txt: Save Game, Reset settings"),
	row(cMapEditor, "Map editor", "Редактор карт", ""),
	row(cSettings, "Settings", "Настройки", ""),
	row(cClose, "Close", "Закрыть", "main.txt: Close"),
	row(cAbout, "About", "О программе", ""),

	row(cFrontPage, "Front page", "На главную", ""),
	row(cGameFolders, "Game folders", "Папки игр", ""),
	row(cNameFirst, "Rage of Mages", "Аллоды: Печать Тайны", ""),
	row(cNameSecond, "Rage of Mages II: Necromancer", "Аллоды II: Повелитель Душ", ""),
	row(cFrontMods, "Modules", "Подключаемые модули", ""),
	row(cFrontEditor, "Editor", "Редактор", ""),
	row(cFrontExit, "Exit", "Выход", ""),
	row(cFrontBack, "Back", "Назад", ""),
	row(cWhichEditor, "Editor: which game?", "Редактор: какая игра?", ""),
	row(cNameGame, "Choose a game folder first", "Сначала укажите папку игры", ""),
	row(cFoundGame, "Found: %s", "Нашлась сама: %s", ""),
	row(cClickTake, "Click to use it", "Нажмите, чтобы взять ее", ""),
	row(cClickName, "Click to choose its folder", "Нажмите, чтобы указать папку", ""),
	row(cNameTheFolder, "The folder of the game %s", "Папка игры %s", ""),
	row(cHintPlain, "Play without modules", "Играть без модулей", ""),
	row(cHintMods, "Play. Modules on: %d", "Играть. Модулей включено: %d", ""),
	row(cHintRefused, "Will not start: mod %s: %s", "Не запустится: мод %s: %s", ""),
	row(cFolderOther, "This is the folder of the other game, %s; it was taken as such", "Это папка другой игры, %s; она указана для нее", ""),
	row(cFrontTitle, "Starter %s", "Стартер %s", ""),
	row(cFolderTaken, "folder taken: %s", "папка указана: %s", ""),
	row(cFolderNotTaken, "This folder was not taken: %s", "Эта папка не подошла: %s", ""),
	row(cNoFiles, "missing %s", "нет файлов: %s", ""),
	row(cMixedShort, "main.res and world.res are of different games", "main.res и world.res от разных игр", ""),
	row(cSameNames, "%s differ only in letter case", "%s различаются только регистром букв", ""),
	row(cCannotRead, "%s cannot be read", "%s не читается", ""),
	row(cBaseDemo, "Rage of Mages demo 1.01", "Аллоды: Печать Тайны, демо 1.01", ""),
	row(cBaseFirstEN, "Rage of Mages, English", "Аллоды: Печать Тайны, английская", ""),
	row(cBaseFirstRU, "Rage of Mages, Russian", "Аллоды: Печать Тайны, русская", ""),
	row(cBaseSecondEN, "Rage of Mages II, English", "Аллоды II: Повелитель Душ, английская", ""),
	row(cBaseSecondRU, "Rage of Mages II, Russian", "Аллоды II: Повелитель Душ, русская", ""),
	row(cBaseFirst, "Rage of Mages, unrecognised build", "Аллоды: Печать Тайны, неизвестная сборка", ""),
	row(cBaseSecond, "Rage of Mages II, unrecognised build", "Аллоды II: Повелитель Душ, неизвестная сборка", ""),
	row(cBuildExact, "exact build", "точная сборка", ""),
	row(cBuildLike, "unrecognised build, matched by language", "неизвестная сборка, определена по языку", ""),
	row(cBuildUnknown, "unrecognised build and language", "неизвестные сборка и язык", ""),
	row(cDemoMissions, "ships missions 41, 51 and 91 only; the campaign registry declares the full set", "в ней только миссии 41, 51 и 91, а в списке кампании они все", ""),
	row(cDemoLacks, "ships no character generation, document or training art", "в ней нет создания персонажа, картинок документов и обучения", ""),
	row(cStarterLang, "Starter language", "Язык стартера", ""),
	row(cLangName, "English", "Русский", ""),
	row(cLangMark, "EN", "RU", ""),
	row(cHintEditor, "Open %s in the editor", "Открыть в редакторе «%s»", ""),

	row(cReadSettingsFailed, "cannot read settings %s: %v", "не удалось прочитать установки %s: %v", ""),
	row(cSettingsLine, "settings %s: %s (%d such line(s); the lines are kept as they are)", "установки %s: %s (таких строк: %d; строки оставлены как есть)", ""),
	row(cFolderNotWritable, "settings folder is not writable, Save settings will fail: %v", "папка установок закрыта для записи, \"Сохранить установки\" не сработает: %v", ""),
	row(cModNoFolder, "mod %s has no usable folder", "у мода %s нет пригодной папки", ""),
	row(cModError, "mod %s: %v", "мод %s: %v", ""),
	row(cModFolderMissing, "%s: folder not found in the mods directory", "%s: папка не найдена среди модов", ""),
	row(cProblemMissing, "folder not found", "папка не найдена", ""),
	row(cModCannotEnable, "mod %s cannot be enabled: %s", "мод %s нельзя включить: %s", ""),
	row(cTypeFolder, "type or paste the folder of a game first", "сначала введите или вставьте папку игры", ""),
	row(cNotFolder, "%s is not a folder", "%s - не папка", ""),
	row(cAdded, "added %s: %s", "добавлено %s: %s", ""),
	row(cAddedNotInstall, "added %s, but it is not an install: %s", "добавлено %s, но папка не годится: %s", ""),
	row(cSaveFailed, "cannot save settings: %v", "не удалось сохранить установки: %v", "dialogs.txt: Save Game, Reset settings"),
	row(cSaved, "settings saved to %s", "установки сохранены в %s", "dialogs.txt: Reset settings"),
	row(cNoBaseSelected, "no base game selected", "основная игра не выбрана", ""),
	row(cBaseNotInstall, "base %s is not an install: %s", "%s не годится: %s", ""),
	row(cModUnusable, "mod %s is enabled but cannot be used: %s", "мод %s включен, но непригоден: %s", ""),
	row(cGameNotFound, "game program not found: %s", "программа игры не найдена: %s", ""),
	row(cCannotPlay, "cannot play: %v", "не удалось начать игру: %v", ""),
	row(cCannotStart, "cannot start %s: %v", "не удалось запустить %s: %v", ""),
	row(cStarted, "started %s", "запущено: %s", ""),
	row(cGameFailed, "the program ended with an error: %s", "программа закрылась с ошибкой: %s", ""),
	row(cCrashReport, "crash report %s in the folder", "отчет о сбое %s в папке", ""),
	row(cOpenFolder, "Open folder", "Открыть папку", ""),
	row(cCannotCheck, "cannot check: %v", "не удалось проверить: %v", ""),
	row(cRunningCheck, "running %s -check ...", "выполняется %s -check ...", ""),
	row(cEditorNotFound, "map editor not found: %s", "редактор карт не найден: %s", ""),
	row(cCannotOpenEditor, "cannot open the map editor: %v", "не удалось открыть редактор карт: %v", ""),
	row(cCheckingEditor, "checking %s on %s ...", "проверка %s на %s ...", ""),
	row(cEditorCannotOpen, "the map editor cannot open this base: %v", "редактор карт не может открыть эту игру: %v", ""),
	row(cCheckFailed, "check failed: %v", "проверка не пройдена: %v", ""),
	row(cCheckPassed, "check passed", "проверка пройдена", ""),

	row(cUnrecognised, " (unrecognised build)", " (неизвестная сборка)", ""),
	row(cHasLimits, ", has limits", ", есть ограничения", ""),
	row(cInstallOf, "%s install", "копия игры, язык %s", ""),
	row(cNoCharGen, "no character generation, new game opens mission %d", "нет создания персонажа, новая игра открывает миссию %d", "main.txt: New Character, Mission Completed"),
	row(cBadVolume, "volume %q is not a number from 0 to 100", "громкость %q - не число от 0 до 100", "dialogs.txt: Music volume"),
	row(cPickerMission, "picker and mission cannot both be set", "выбор карты и номер миссии нельзя задать вместе", ""),
	row(cBadMission, "mission %q is not a positive number", "миссия %q - не положительное число", ""),
	row(cExtraQuote, "extra arguments have an unmatched quote", "в дополнительных аргументах не закрыта кавычка", ""),
	row(cExtraMode, "remove %s from extra arguments to run the check", "для проверки уберите %s из дополнительных аргументов", ""),

	row(cBaseGone, "%s  %s  folder not found", "%s  %s  папка не найдена", ""),
	row(cBaseError, "%s  %s  cannot be used: %s", "%s  %s  не годится: %s", ""),
	row(cFolderGone, "Folder not found: %s", "Папка не найдена: %s", ""),
	row(cFolderGoneDo, "Check the drive and the path, or choose another folder.", "Проверьте диск и путь или укажите другую папку.", ""),
	row(cNotGame, "Not a game folder. Missing files: %s", "Это не папка игры. Нет файлов: %s", ""),
	row(cNotGameDo, "Choose the game folder, the one that holds main.res", "Укажите папку игры, ту, где лежит main.res", ""),
	row(cNotGameCopy, "A disc or a part of the folder is not enough: copy all the .res files of the game.", "Диска или части папки мало: скопируйте все файлы .res игры.", ""),
	row(cIncomplete, "The copy of %s is incomplete. Missing files: %s", "Копия %s неполная. Нет файлов: %s", ""),
	row(cIncompleteDo, "Copy these files from the same game.", "Скопируйте эти файлы из той же игры.", ""),
	row(cUnreadable, "The folder cannot be read: %s", "Папка не читается: %s", ""),
	row(cUnreadableDo, "Check access rights and that no two file names differ only in letter case.", "Проверьте права доступа и нет ли имен, различающихся только регистром букв.", ""),
	row(cOtherGame, "main.res and world.res are of different games of the series.", "main.res и world.res от разных игр серии.", ""),
	row(cOtherGameDo, "Copy all the .res files from one game.", "Скопируйте все файлы .res из одной игры.", ""),
	row(cDamaged, "main.res cannot be read: it is damaged or copied only in part.", "main.res не читается: файл поврежден или скопирован не до конца.", ""),
	row(cDamagedDo, "Copy main.res again from the game.", "Скопируйте main.res из игры еще раз.", ""),
	row(cUntested, "This edition or language was not tested. All main files are there, you can play.", "Это издание или язык не проверялись. Основные файлы на месте, играть можно.", ""),
	row(cStartedUntried, "started %s; this edition or language was not tested", "запущено: %s; это издание или язык не проверялись", ""),

	row(cAboutHead, "About AgainROM", "О программе AgainROM", ""),
	row(cAboutVersions, "Game version: %s    Starter version: %s", "Версия игры: %s    Версия стартера: %s", ""),
	row(cAboutEngine, "An independent engine for Rage of Mages and Rage of Mages II,", "Независимый движок для игр \"Аллоды: Печать тайны\" и \"Аллоды II: Повелитель душ\".", ""),
	row(cAboutNotMade, "not made by Nival, Monolith or Buka.", "Nival, Monolith и Бука к нему отношения не имеют.", ""),
	row(cAboutLicence, "Licence: GPL-3.0-or-later (file LICENSE). It comes without any warranty.", "Лицензия: GPL-3.0-or-later (файл LICENSE). Без каких-либо гарантий.", ""),
	row(cAboutRepository, "Source code: %s", "Исходный код: %s", ""),
	row(cAboutProblems, "Report a problem: %s", "Сообщить о проблеме: %s", ""),
	row(cAboutProfile, "Profile folder: %s", "Папка профиля: %s", ""),
	row(cAboutSaves, "Saves folder: %s", "Папка сохранений: %s", ""),
	row(cAboutComponents, "Components used:", "Использованные компоненты:", ""),
	row(cAboutTexts, "Notices and licence texts: %s", "Уведомления и тексты лицензий: %s", ""),
	row(cAboutNoNotices, "Notices: THIRD_PARTY_NOTICES.md and LICENSES in the source code.", "Уведомления: THIRD_PARTY_NOTICES.md и LICENSES в исходном коде.", ""),
}

var captionIndex = func() map[captionID]captionRow {
	m := make(map[captionID]captionRow, len(captionRows))
	for _, r := range captionRows {
		m[r.id] = r
	}
	return m
}()

// caption is the caption id in lang, formatted with args, else in the
// reference language.
func caption(lang string, id captionID, args ...any) string {
	r, ok := captionIndex[id]
	if !ok {
		panic("starter: no caption " + string(id))
	}
	s, ok := r.by[lang]
	if !ok {
		s = r.by[locale.Fallback]
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// captionError is an error whose text is a caption, so the window can show it
// in the language of the selected base.
type captionError struct {
	id   captionID
	args []any
}

func (e *captionError) Error() string { return caption(locale.Fallback, e.id, e.args...) }

func captionErr(id captionID, args ...any) error { return &captionError{id, args} }

// t is a caption in the starter's language, an error among args as errText.
func (a *app) t(id captionID, args ...any) string {
	said := make([]any, len(args))
	for i, arg := range args {
		if err, ok := arg.(error); ok {
			arg = a.errText(err)
		}
		said[i] = arg
	}
	return caption(a.lang(), id, said...)
}

// worded is a part of a caption that is itself put into words: it is asked at
// each showing, so it follows a change of the language.
type worded func() string

func (w worded) String() string { return w() }

// errText is err as the window shows it: a caption error in the starter's
// language, any other error as it reads.
func (a *app) errText(err error) string {
	var ce *captionError
	if errors.As(err, &ce) {
		return a.t(ce.id, ce.args...)
	}
	return err.Error()
}
