# 1. The two buttons on the square of Plagat, and the window each of them opens.
ui.entry("town", tr("School", "Школа"), school_room, at=(461, 335), town="plagat", style="plate")
ui.entry("town", tr("Classes", "Уроки"), class_room, at=(545, 335), town="plagat", style="button")


# 2. The two windows. A button names the function that runs when it is pressed.

# Each skill has a button with its price.
def school_room(view):
    return ui.room(
        ui.panel((16, 10), (432, 340),
            ui.heading(tr("Skills", "Навыки")),
            [ui.row(ui.value(skill.name, skill.level), lesson_button(skill))
             for skill in view.hero.skills],
            ui.value(tr("Gold", "Золото"), view.gold)),
        book=True)


def lesson_button(skill):
    if skill.level < skill.limit:
        return ui.button(skill.id, lesson_price(skill.level), on_press=buy_lesson)
    return ui.text(tr("At limit", "Предел"))


# The four commands use the skill picked in the list.
def class_room(view):
    skill = chosen_skill(view)
    price = lesson_price(skill.level)
    return ui.room(
        ui.panel((16, 10), (432, 290),
            ui.heading(tr("Choose a skill", "Выберите навык")),
            ui.list("skill", [(row.name, row.level) for row in view.hero.skills], rows=5),
            ui.value(tr("Gold", "Золото"), view.gold)),
        commands=[
            ui.button("train", tr("Train", "Обучение"), line=price,
                      tip=tr("One more level", "Ещё один уровень"), on_press=train),
            ui.button("practice", tr("Practice", "Практика"), line=practice_price(skill.level),
                      tip=tr("100 experience in this skill", "100 опыта в этом навыке"), on_press=practice),
            ui.button("forget", tr("Forget", "Забыть"), line=forget_refund(skill.level),
                      tip=tr("One level less, part of the gold back", "Минус уровень, часть золота вернётся"), on_press=forget),
            ui.button("exit", tr("Exit", "Выход"), line=view.gold - price,
                      tip=tr("The gold left after a lesson", "Столько золота останется после урока"), on_press=ui.close),
        ],
        book=True)


# The first row is selected when the list opens.
def chosen_skill(view):
    return view.hero.skills[view.local.get("skill", 0)]


# 3. What the buttons do.

def buy_lesson(press):
    for skill in press.hero.skills:
        if skill.id == press.id:
            learn(press.hero, skill)


def train(press):
    learn(press.hero, chosen_skill(press.view))


def learn(hero, skill):
    if skill.level >= skill.limit:
        refuse(tr("This skill is at its limit.", "Этот навык уже на пределе."))
    pay(lesson_price(skill.level))
    modify_skill(hero, skill.id, 1)


def practice(press):
    skill = chosen_skill(press.view)
    if skill.level == 0:
        refuse(tr("Learn the first level before you practice.", "Сначала получите первый уровень."))
    if skill.level >= skill.limit:
        refuse(tr("This skill is at its limit.", "Этот навык уже на пределе."))
    pay(practice_price(skill.level))
    give_experience(press.hero, 100, skill.id)


def forget(press):
    skill = chosen_skill(press.view)
    if skill.level <= 1:
        refuse(tr("Keep the first level.", "Первый уровень нужно сохранить."))
    refund = forget_refund(skill.level)
    if press.view.gold + refund > 2147483647:
        refuse(tr("The purse is full.", "В кошельке нет места."))
    modify_skill(press.hero, skill.id, -1)
    modify_gold(press.hero, refund)


# 4. Prices.

# Price of a lesson = 200 * 1.1 ^ level, without the fraction.
FIRST_LESSON_PRICE = 200

# Scripts have whole numbers only. The price is counted in billionths of a coin,
# so the fraction is not lost on the way.
PRICE_SCALE = 1000000000


def lesson_price(level):
    scaled_price = FIRST_LESSON_PRICE * PRICE_SCALE
    for step in range(level):
        scaled_price = scaled_price * 11 // 10
    return scaled_price // PRICE_SCALE


def practice_price(level):
    return lesson_price(level) // 2


def forget_refund(level):
    return lesson_price(level) // 4
