NAME = tr("Trainer", "Тренер")
HEAL = 50
POTION = 150
MIND = 3000
LESSON = tr("The button shows the lesson price.", "На кнопке указана цена урока.")


ui.entry("town", NAME, room, at=(290, 40), town="kaarg",
         tip=tr("Lessons, healing and potions", "Уроки, лечение и зелья"))


def room(v):
    return ui.room(
        ui.panel((16, 10), (432, 304),
            ui.heading(tr("Skills", "Навыки")),
            [ui.row(ui.value(s.name, s.level), ui.button(s.id, s.school_price, tip=LESSON, on_press=lesson)) for s in v.hero.skills]),
        ui.panel((16, 322), (432, 112),
            ui.value(tr("Gold", "Золото"), v.gold),
            ui.text(tr("Prices are shown in gold.",
                       "Цены указаны в золоте."))),
        commands=[
            ui.button("heal", tr("Heal", "Лечение"), line=HEAL, on_press=heal,
                      tip=tr("Price of healing", "Цена лечения")),
            ui.button("potion", tr("Potion", "Зелье"), line=POTION, on_press=potion,
                      tip=tr("Price of a potion", "Цена зелья")),
            ui.button("mind", tr("Mind", "Разум"), line=MIND, on_press=mind,
                      tip=tr("Price of training", "Цена обучения")),
        ],
        pack=True, book=True)


def lesson(p):
    for s in p.hero.skills:
        if p.id == s.id:
            ui.message(s.name)


def heal(p):
    ui.message(tr("Healing", "Лечение"))


def potion(p):
    ui.message(tr("Healing potion", "Лечебное зелье"))


def mind(p):
    ui.message(tr("Mind training", "Развитие разума"))
