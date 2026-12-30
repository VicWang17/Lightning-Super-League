"""Read-only calculations for SCOPE-01. Does not run the match engine or write a save."""
from pathlib import Path
import sys
from types import SimpleNamespace as Row

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "backend"))
from app.core.training_config import list_templates, list_training_items, get_training_item
from app.core.formats import SeasonTimelineConfig
from app.models.player import PlayerPosition
from app.models.season import FixtureType
from app.services.player_fatigue_service import PlayerFatigueService as F
from app.services.training_service import TrainingService as T
from app.services.training_growth_service import TrainingGrowthService as G

def mid(fitness=100):
    return Row(fitness=fitness, fatigue=0, sta=10, position=PlayerPosition.MF, current_injury=None, traits=[], body_wear={}, age=24)

def baseline():
    print("courses excluding match", sum(i.category != 'match' for i in list_training_items()),
          "templates", len(list_templates()))
    print("fitness => kickoff", [(n, F.calculate_initial_stamina(mid(n))) for n in (0, 1, 100)])
    print("group multipliers", [G.calculate_group_fit(k) for k in ("team","groups_2","groups_3")])
    # Three mornings of two different groups doing the same course. A third group rests.
    plans = [Row(id=i, training_item_id=None, groups=[
        dict(training_item_id="rondo_4v2", player_ids=[p]) for p in ("A","B")
    ]+[dict(training_item_id="full_rest", player_ids=["C"])]) for i in range(3)]
    n = T._count_recent_training_items(plans)["rondo_4v2"]
    print("team-plan count and factor", n, G.calculate_diminishing_factor(n))
    for player in "ABC":
        n = sum(player in g["player_ids"] and g["training_item_id"] == "rondo_4v2"
                for plan in plans for g in plan.groups)
        print("if attended as scheduled", player, n, G.calculate_diminishing_factor(n))
    # Controlled load only. Each match precedes the 22:00 daily settlement.
    template = next(t for t in list_templates() if t.id=="standard_microcycle")
    for case in ("no_course", "standard", "rest", "two_tactics"):
        p = mid()
        history = []
        for i in range(6):
            history.append(F.calculate_initial_stamina(p))
            F.apply_match_load(p, 50, FixtureType.LEAGUE)
            courses = {"no_course": [], "standard": template.schedule[i][:2],
                       "rest": ["full_rest"], "two_tactics": ["build_up_2_3","central_compactness"]}[case]
            for key in courses:
                course = get_training_item(key)
                if course.intensity != "hard" or F.can_do_high_intensity_training(p):
                    F.apply_training_load(p,course)
            # Mirror the flags currently passed by SeasonService._apply_training_day_recovery.
            intensities = {get_training_item(key).intensity for key in courses}
            hard = "hard" in intensities
            kind = ("high_intensity_training" if hard else
                    "light_training" if intensities and intensities <= {"light","recovery"}
                    else "normal_training")
            F.apply_daily_recovery(p,had_high_intensity_training=hard,activity_type=kind)
        print(case, "kickoff 1-6", history, "after day 6", p.fitness, p.fatigue)

def evolve(v, activity, retention, speed):
    retained = v * retention
    return retained + (1 - retained) * speed * min(1.0, activity)

def example(days, drills, mins, paired):
    # Isolated combination. Two symmetric players train the same action and play together.
    t = c = 0.0
    for i in range(days):
        work = min(1, mins/50)
        lesson = min(1, drills)
        t = evolve(t, .70*lesson+.30*work, .965, .18)
        c = evolve(c, .30*lesson*paired+.70*work, .975, .13)
    return t, c

def error_ms(t, c):
    return 250*(1-.04*t-.02*c)

def proposal():
    for name, drills, mins, paired in [
        ("together",1,50,1),("bench",1,0,1),("short_sub",1,5,1),
        ("split",1,50,0),("match_only",0,50,0),("triple",3,50,1)]:
        for days in (7,14,28):
            t,c=example(days,drills,mins,paired)
            print(name, days, f"T={t:.3f} C={c:.3f} timing={error_ms(t,c):.2f}ms")
    assert example(7,3,50,1) == example(7,1,50,1)
    assert example(28,0,0,1) == (0,0)
    assert example(7,1,5,1)[1] < example(7,1,50,1)[1]
    assert error_ms(1,1) == 235
    t,c=example(14,1,50,1)
    print("14 days then 7 idle", round(t*.965**7,3), round(c*.975**7,3))
    # Days 1-14 of the reference calendar. No cup starts, one relevant session per non-league day.
    for name, common, overlap, joint in (("regular",50,50,1), ("sub",50,10,1),
                                          ("split",50,50,0), ("training_only",0,0,1)):
        t1=t2=c=0.0
        for day in range(1,15):
            game = day in SeasonTimelineConfig().league_days
            lesson = int(not game)
            t1 = evolve(t1, .70*lesson+.30*game*common/50,.965,.18)
            t2 = evolve(t2, .70*lesson+.30*game*overlap/50,.965,.18)
            c = evolve(c, .30*lesson*joint+.70*game*overlap/50,.975,.13)
        print("calendar",name, f"T1={t1:.3f} T2={t2:.3f} C={c:.3f} timing={error_ms((t1+t2)/2,c):.2f}ms")
    print("one new signing, affected starter pairs", 7, "out of", 8*7//2)
    print("roster 18, world 256 pair count", 18*17//2*256)

if __name__ == "__main__":
    baseline()
    proposal()
