# Two guards of a computer side stand beside its first unit, patrol a cell six
# cells away, and attack a person's unit that comes within five cells.
KIND = "orc_sword"
SEE = 5
FAR = 6
ROUND = [(0, -1), (1, 0), (0, 1), (-1, 0), (1, -1), (1, 1), (-1, 1), (-1, -1)]


def on_second(e):
    if e.time == 1:
        start(e)
        return
    if e.state.first < 0:
        return
    players = get_players()
    for u in get_units(owner=e.state.owner):
        if u.type != KIND or (u.id != e.state.first and u.id != e.state.second):
            continue
        target = person(u, players)
        if u.id == e.state.first:
            if e.state.first_attacks:
                if target == None and patrol(u):
                    set_state("first_attacks", False)
            elif target != None:
                order_unit(u, "attack", target)
                set_state("first_attacks", True)
        elif e.state.second_attacks:
            if target == None and patrol(u):
                set_state("second_attacks", False)
        elif target != None:
            order_unit(u, "attack", target)
            set_state("second_attacks", True)


def start(e):
    players = get_players()
    for u in get_units():
        for p in players:
            if p.id == u.owner and not p.human:
                spawn_guards(e, u)
                return


def spawn_guards(e, around):
    made = 0
    for d in ROUND:
        if made == 2:
            return
        ground = cell(around.x + d[0], around.y + d[1], KIND)
        if ground.passable and ground.free:
            g = spawn_unit(KIND, around.x + d[0], around.y + d[1], around.owner)
            made = made + 1
            if made == 1:
                set_state("first", g.id)
            else:
                set_state("second", g.id)
            set_state("owner", g.owner)
            patrol(g)


def patrol(u):
    for d in ROUND:
        x = u.x + d[0] * FAR
        y = u.y + d[1] * FAR
        if cell(x, y).passable:
            order_unit(u, "patrol", (x, y))
            return True
    return False


def person(u, players):
    for v in get_units(near=u, reach=SEE):
        for p in players:
            if p.id == v.owner and p.human:
                return v
    return None
