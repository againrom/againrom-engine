# An orc bursts when it dies: a Fire Ball lands on its cell and burns who stands
# there. Nobody cast it, so a death by it is nobody's kill.
KIND = "orc"


def on_kill(e):
    if e.target.kind == KIND:
        place = (e.target.x, e.target.y)
        cast_spell(place, "Fire_Ball", place)
