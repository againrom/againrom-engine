ui.entry("town", tr("Enchanter", "Чародей"), enchanter, hero="any", at=(226, 406))


def pick(view, name, choices):
    if choices:
        index = view.local.get(name, 0)
        return choices[min(index, len(choices) - 1)]
    return None


def order(view):
    worn = view.hero.worn if view.hero else []
    item = pick(view, "piece", worn)
    effects = item.effects if item else []
    keep = tr("Keep all", "Сохранить все")
    old = [effects[i - 1] if i else None for i in range(len(effects) + 1)]
    selected = pick(view, "old", old)
    remove = selected.word if selected else None
    choices = enchant_choices(item, replace=remove) if item else []
    effect = pick(view, "effect", choices)
    starts = range(effect.minimum, effect.limit + 1, 256) if effect else []
    start = pick(view, "start", starts)
    amounts = range(start, min(start + 256, effect.limit + 1)) if effect else []
    amount = pick(view, "amount", amounts)
    made = enchanted(item, effect.word, amount, replace=remove) if effect else None
    return {"worn": worn, "item": item, "old": [x.name if x else keep for x in old],
            "remove": remove, "choices": choices, "effect": effect,
            "starts": starts, "amounts": amounts, "amount": amount, "made": made}


def enchanter(view):
    offer = order(view)
    item = offer["item"]
    starts = offer["starts"]
    return ui.room(
        ui.panel((0, 0), (464, 480),
            ui.row(ui.heading(tr("Enchanter", "Чародей")), ui.value(tr("Gold", "Золото"), view.gold)),
            ui.row(ui.text(tr("Worn", "Надето")), ui.text(tr("Replace", "Заменить"))),
            ui.row(ui.list("piece", [x.name for x in offer["worn"]], rows=3),
                   ui.list("old", offer["old"], rows=3)),
            ui.row(ui.item(item), ui.text(item.name), ui.value(tr("Capacity", "Ёмкость"), item.capacity)) if item else None,
            ui.row(ui.text(tr("Effect and level", "Эффект и уровень")), ui.text(tr("Amount", "Прибавка"))),
            ui.row(ui.list("effect", [(x.name, x.value) for x in offer["choices"]], rows=3),
                   ui.list("start", [n for n in starts], rows=3) if len(starts) > 1 else None,
                   ui.list("amount", [n for n in offer["amounts"]], rows=3)),
            card(offer)),
        commands=[ui.button("buy", tr("Buy", "Купить"), on_press=buy)])


def card(offer):
    item = offer["item"]
    made = offer["made"]
    if not item:
        return ui.text(tr("Nothing worn", "Нет надетых вещей"))
    if item.capacity <= 0:
        return ui.text(tr("This item has no capacity", "У вещи нет ёмкости"))
    if not offer["choices"]:
        return ui.text(tr("No effect fits", "Нет подходящих эффектов"))
    price = made.price - item.price
    cost = ui.value(tr("Price", "Цена"), price) if price > 0 else ui.text(tr("Not for sale", "Не продаётся"))
    return ui.row(ui.item(made), ui.row(ui.text(made.name), cost),
                  ui.list("details", [line for line in made.lines], rows=4))


def buy(press):
    offer = order(press.view)
    item = offer["item"]
    made = offer["made"]
    if not made or made.price <= item.price:
        refuse(tr("Not for sale", "Не продаётся"))
    pay(made.price - item.price)
    enchant_item(press.hero, item, offer["effect"].word, offer["amount"], replace=offer["remove"])
