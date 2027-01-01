# A squirrel stands beside the hero for LIFE seconds of a mission, then is gone.
KIND = "squirrel"
LIFE = 30
ROUND = [(0, -1), (1, 0), (0, 1), (-1, 0), (1, -1), (1, 1), (-1, 1), (-1, -1)]


def on_second(e):
    if e.time == 1 and len(e.party) > 0:
        hero = e.party[0]
        for step in ROUND:
            ground = cell(hero.x + step[0], hero.y + step[1], KIND)
            if ground.passable and ground.free:
                pet = spawn_unit(KIND, hero.x + step[0], hero.y + step[1], hero.owner)
                set_state("pet", pet.id)
                set_state("owner", pet.owner)
                set_state("left", LIFE)
                return
    if e.state.left == 0 or modify_state("left", -1) > 0:
        return
    for u in get_units(owner=e.state.owner):
        # In the second game a new unit can get the number of a fallen one.
        if u.id == e.state.pet and u.type == KIND:
            remove_unit(u)
