# Counts the potions each hero drinks in his own memory and shows the word
# and the count over him.
def on_item_used(e):
    if e.item and e.item.kind == "potion":
        n = modify_state("drunk", 1, hero=e.unit)
        ui.float_text(e.unit, e.item.word, " ", n)
