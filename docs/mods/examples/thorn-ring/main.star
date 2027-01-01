# A plain silver ring takes 2 health from its bearer each five seconds,
# but never the last of it.
HARM = 2


def on_second(e):
    if e.time % 5 != 0:
        return
    for u in e.party:
        rings = [i for i in u.worn if i.word == "Uncommon Silver Ring"]
        if len(rings) > 0 and u.hp > HARM:
            modify_hp(u, -HARM)
            ui.float_text(u, "-", HARM)
