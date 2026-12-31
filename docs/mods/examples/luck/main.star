def on_kill(e):
    if e.party and chance(e.settings.luck):
        modify_gold(e.attacker, e.settings.gold)
        ui.float_text(e.attacker, "+", e.settings.gold, color=0xffd040)
