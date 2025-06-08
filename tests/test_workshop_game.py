from fluxibri.workshop.gameplay import WorkshopGame


def test_record_comment_updates_scores():
    game = WorkshopGame()
    game.record_comment("Alice", "Idea1", ["foo", "bar"])
    assert game.candidate_scores["Idea1"] == 2
    assert game.persona_scores["Alice"] == 2

    game.record_comment("Bob", "Idea1", ["x"])
    assert game.candidate_scores["Idea1"] == 3
    assert game.persona_scores["Bob"] == 1


def test_ranked_candidates_sorted_desc():
    game = WorkshopGame()
    game.record_comment("Alice", "Idea1", ["a", "b"])
    game.record_comment("Bob", "Idea2", ["c", "d"])
    game.record_comment("Carl", "Idea1", ["e"])

    ranking = game.ranked_candidates()
    assert ranking == [("Idea1", 3), ("Idea2", 2)]
