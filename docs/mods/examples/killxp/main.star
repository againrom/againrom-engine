def on_experience(e):
    pass


def on_kill(e):
    to = e.party if e.settings.credit == "party" else e.attacker
    for gain in give_experience(to, max(e.value, 1)):
        ui.float_text(gain.unit, "+", gain.amount, " XP", color=0x60ff90)
