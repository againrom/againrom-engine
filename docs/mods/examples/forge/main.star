ui.entry("town", tr("Smithy", "Кузница"), smithy, hero="any", at=(226, 443))


# Each place has a word for the tables and a name for the list.
places = [
    ("weapon", tr("Weapon", "Оружие")),
    ("shield", tr("Shield", "Щит")),
    ("head", tr("Head", "Голова")),
    ("body", tr("Body", "Тело")),
    ("outer", tr("Outerwear", "Верхняя одежда")),
    ("bracers", tr("Bracers", "Наручи")),
    ("gloves", tr("Gloves", "Перчатки")),
    ("boots", tr("Boots", "Сапоги")),
    ("ring", tr("Ring", "Кольцо")),
    ("amulet", tr("Amulet", "Амулет")),
    ("legs", tr("Legs", "Ноги")),
]


def pick(view, name, choices):
    if choices:
        index = view.local.get(name, 0)
        return choices[min(index, len(choices) - 1)]
    return None


# A new pick can shorten the next list or leave it empty.
def order(view):
    place = pick(view, "place", places)
    rows = item_rows(place[0])
    row = pick(view, "row", rows)
    tiers = item_tiers(row.word) if row else []
    tier = pick(view, "tier", tiers)
    materials = item_materials(row.word, tier.word) if tier else []
    material = pick(view, "material", materials)
    item = None
    if material:
        item = find_item(row.word, tier.word, material.word)
    return {"rows": rows, "tiers": tiers, "materials": materials, "item": item}


def smithy(view):
    offer = order(view)
    return ui.room(
        ui.panel((0, 0), (464, 480),
            ui.row(ui.heading(tr("Smithy", "Кузница")), ui.value(tr("Gold", "Золото"), view.gold)),
            ui.row(ui.text(tr("Place", "Место")), ui.text(tr("Shape", "Форма"))),
            ui.row(ui.list("place", [place[1] for place in places], rows=5),
                   ui.list("row", [row.name for row in offer["rows"]], rows=5)),
            ui.row(ui.text(tr("Quality", "Качество")), ui.text(tr("Material", "Материал"))),
            ui.row(ui.list("tier", [tier.name for tier in offer["tiers"]], rows=5),
                   ui.list("material", [m.name for m in offer["materials"]], rows=5)),
            card(view.hero, offer["item"])),
        commands=[ui.button("buy", tr("Buy", "Купить"), on_press=buy)])


def card(hero, item):
    if not item:
        return ui.text(tr("Nothing to make here", "Здесь нечего ковать"))
    details = [ui.text(line) for line in item.lines]
    return ui.row(
        ui.item(item),
        ui.row(ui.text(item.name), ui.value(tr("Price", "Цена"), item.price), warning(hero, item)),
        ui.row(details) if details else None)


def warning(hero, item):
    wearer = "mage" if hero.mage else "fighter"
    if item.wearer != "any" and item.wearer != wearer:
        return ui.text(tr("This hero cannot wear it", "Этот герой не сможет надеть вещь"))
    return None


# Check the order again before taking the gold.
def buy(press):
    item = order(press.view)["item"]
    if not item or item.price <= 0:
        refuse(tr("Not for sale", "Не продаётся"))
    pay(item.price)
    give_item(press.hero, item.word)
