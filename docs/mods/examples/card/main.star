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
