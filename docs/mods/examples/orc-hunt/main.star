NAME = tr("Orc hunt", "Охота на орков")
GOAL = 5
REWARD = 500


def on_kill(e):
    if e.party and e.target.kind == "orc" and e.state.orcs < GOAL:
        if modify_state("orcs", 1) == GOAL:
            modify_state("hunts", 1)
            modify_state("unpaid", 1)
            ui.float_text(e.attacker, "+", REWARD, color=0xffd040)


def line(v):
    if v.state.orcs < GOAL:
        return ui.progress(NAME, v.state.orcs, GOAL)


def collect(p):
    if p.state.unpaid == 0:
        refuse(tr("No reward is due.", "Нет награды к получению."))
    modify_gold(p.hero, REWARD)
    modify_state("unpaid", -1)


def page(v):
    return ui.window(NAME,
        ui.value(tr("Hunts won", "Удачных охот"), v.state.hunts),
        ui.value(tr("Rewards due", "Невыданных наград"), v.state.unpaid),
        ui.button("collect", tr("Collect 500 gold", "Получить 500 золотых"), on_press=collect))


ui.hud(line)
ui.entry("town", NAME, page, hero="any")
