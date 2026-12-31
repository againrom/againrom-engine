NAME = tr("Ward", "Оберег")

def left(hero, now, settings):
    memory = hero.state
    if now < memory.at:
        return settings.size
    return max(settings.size - max(memory.used - (now - memory.at) * settings.refill, 0), 0)

def on_mission_started(e):
    for hero in e.party:
        if hero.state:
            set_state("used", 0, hero=hero)
            set_state("at", 0, hero=hero)

def on_before_damage(e):
    hero = e.target
    if hero.state and hero.hp > 0:
        rest = left(hero, e.time, e.settings)
        takes = min(e.damage, rest)
        if takes > 0:
            set_state("used", e.settings.size - rest + takes, hero=hero)
            set_state("at", e.time, hero=hero)
            return e.damage - takes

def bar(v):
    if v.hero and v.hero.state:
        return ui.progress(NAME, left(v.hero, v.time, v.settings), v.settings.size)

def page(v):
    return ui.window(NAME, bar(v), ui.value(tr("Points back a second", "Возвращается за секунду"), v.settings.refill))

ui.entry("hero", NAME, page, hero="any")
ui.hud(bar)
