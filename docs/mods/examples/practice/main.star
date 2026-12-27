def on_training(e):
    if e.miss:
        return e.settings.miss
    return e.settings.taken
