import assert from "node:assert/strict";
import {
  createGame,
  step,
  nextDirection,
  getEmptyCells,
  placeFood,
} from "../logic.js";

function rngSequence(values) {
  let index = 0;
  return () => {
    const value = values[index % values.length];
    index += 1;
    return value;
  };
}

function runTests() {
  {
    const state = createGame({ rows: 4, cols: 4, rng: () => 0 });
    assert.equal(state.snake.length, 1, "starts with one segment");
    assert.deepEqual(state.food, { r: 0, c: 0 }, "food placed in first empty cell");
  }

  {
    const base = {
      rows: 5,
      cols: 5,
      snake: [{ r: 2, c: 2 }],
      direction: "right",
      nextDirection: "right",
      food: { r: 2, c: 4 },
      score: 0,
      gameOver: false,
      paused: false,
    };
    const moved = step(base, null, () => 0.2);
    assert.deepEqual(moved.snake[0], { r: 2, c: 3 }, "moves in direction");
  }

  {
    const base = {
      rows: 5,
      cols: 5,
      snake: [{ r: 2, c: 2 }],
      direction: "right",
      nextDirection: "right",
      food: { r: 2, c: 3 },
      score: 0,
      gameOver: false,
      paused: false,
    };
    const grown = step(base, null, () => 0);
    assert.equal(grown.snake.length, 2, "grows when eating food");
    assert.equal(grown.score, 1, "increments score");
    assert.ok(
      grown.food && !(grown.food.r === 2 && grown.food.c === 3),
      "spawns new food"
    );
  }

  {
    const base = {
      rows: 4,
      cols: 4,
      snake: [
        { r: 1, c: 2 },
        { r: 1, c: 1 },
        { r: 1, c: 0 },
      ],
      direction: "left",
      nextDirection: "left",
      food: { r: 3, c: 3 },
      score: 0,
      gameOver: false,
      paused: false,
    };
    const collided = step(base, null, () => 0.5);
    assert.equal(collided.gameOver, true, "detects self collision");
  }

  {
    const base = {
      rows: 4,
      cols: 4,
      snake: [{ r: 0, c: 0 }],
      direction: "up",
      nextDirection: "up",
      food: { r: 3, c: 3 },
      score: 0,
      gameOver: false,
      paused: false,
    };
    const collided = step(base, null, () => 0.2);
    assert.equal(collided.gameOver, true, "detects wall collision");
  }

  {
    const direction = nextDirection("left", "right");
    assert.equal(direction, "left", "blocks reversing direction");
  }

  {
    const empties = getEmptyCells(2, 2, [{ r: 0, c: 0 }]);
    assert.equal(empties.length, 3, "counts empty cells");
  }

  {
    const base = {
      rows: 2,
      cols: 2,
      snake: [
        { r: 0, c: 0 },
        { r: 0, c: 1 },
        { r: 1, c: 0 },
      ],
      direction: "right",
      nextDirection: "right",
      food: { r: 1, c: 1 },
      score: 0,
      gameOver: false,
      paused: false,
    };
    const placed = placeFood(base, rngSequence([0.1]));
    assert.deepEqual(placed.food, { r: 1, c: 1 }, "places food in only empty cell");
  }

  console.log("All tests passed.");
}

runTests();
