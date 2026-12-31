NAME = tr("Mender", "Целитель")

def on_spell_hit(e):
    mage = e.attacker
    patient = e.target
    if not (e.healed and e.party and mage.mage and patient and patient.owner == mage.owner):
        return
    ui.float_text(patient, "+", e.healed, color=0x60ff60)
    for gain in give_experience(mage, e.healed * e.settings.percent // 100):
        ui.float_text(gain.unit, "+", gain.amount, " XP", color=0x60ff60)

def page(v):
    return ui.window(NAME, ui.slider("percent"))

ui.entry("book", NAME, page, hero="mage", key=True)
