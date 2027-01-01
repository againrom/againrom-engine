MISSION = 20
GUARDS = 14


def on_kill(e):
    if e.mission == MISSION and e.target.type == "npc14_1" and e.state.guards_lost < 3:
        modify_state("guards_lost", 1)


def on_between_missions(e):
    if e.mission == MISSION and e.state.guards_lost > 0:
        modify_hire(GUARDS, -e.state.guards_lost)
