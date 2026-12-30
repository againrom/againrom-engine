NAME = tr("Orc hunt", "Охота на орков")
GOAL = 5
REWARD = 500


def on_kill(e):
    if e.party and e.target.kind == "orc" and e.state.orcs < GOAL:
        if e.state.orcs == GOAL - 1:
            modify_gold(e.attacker, REWARD)
            modify_state("hunts", 1)
            ui.float_text(e.attacker, "+", REWARD, color=0xffd040)
        modify_state("orcs", 1)


def line(v):
    if v.state.orcs < GOAL:
        return ui.progress(NAME, v.state.orcs, GOAL)
    return ui.value(tr("Hunts won", "Удачных охот"), v.state.hunts)


ui.hud(line)
