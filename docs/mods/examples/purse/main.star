START = 100
WIN = 1000


def reward(hero, gold):
    modify_gold(hero, gold)
    ui.float_text(hero, "+", gold, color=0xffd040)


def on_mission_started(e):
    companions = len(e.party) - 1
    if companions > 0:
        reward(e.party[0], START * companions)


def on_mission_won(e):
    reward(e.party[0], WIN)
