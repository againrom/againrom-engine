def on_cast(e):
    for s in e.spells:
        if s.attack and e.hero.mana - s.cost >= e.settings.keep:
            for t in s.targets:
                if t.hp > 0:
                    return (s.id, t.id)
