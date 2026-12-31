# The cells round the killer, in the order they are tried.
ROUND = [(0, -1), (1, 0), (0, 1), (-1, 0), (1, -1), (1, 1), (-1, 1), (-1, -1)]


def on_kill(e):
    fallen = e.target
    if e.attacker == None or fallen.kind != "orc" or e.state.avenged >= e.settings.limit:
        return
    left = e.attacker.x
    top = e.attacker.y
    for step in ROUND:
        x = left + step[0]
        y = top + step[1]
        ground = cell(x, y, fallen)
        if ground.passable and ground.free:
            spawn_unit(fallen.type, x, y, fallen.owner, fallen.tier)
            modify_state("avenged", 1)
            return
