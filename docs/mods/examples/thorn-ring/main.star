# A plain silver ring takes 2 health from each enemy who stands beside its
# bearer, each five seconds. Who dies of it is the bearer's kill.
RING = "Uncommon Silver Ring"
HARM = 2


def on_second(e):
    if e.time % 5 != 0:
        return
    for u in e.party:
        if u.hp <= 0 or not [i for i in u.worn if i.word == RING]:
            continue
        for foe in get_units(near=u, reach=1):
            if get_relation(u.owner, foe.owner) == "hostile":
                deal_damage(foe, HARM, source=u)
