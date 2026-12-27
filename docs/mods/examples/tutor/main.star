def on_cast(e):
    spell = None
    victim = None
    for s in e.spells:
        if s.attack and (not spell or s.level < spell.level):
            weakest = None
            for t in s.targets:
                if t.hp > 0 and (not weakest or t.hp < weakest.hp):
                    weakest = t
            if weakest:
                spell = s
                victim = weakest
    if spell:
        return (spell.id, victim.id)
