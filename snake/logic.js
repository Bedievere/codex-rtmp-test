export const DIRECTIONS = {
  up: { r: -1, c: 0 },
  down: { r: 1, c: 0 },
  left: { r: 0, c: -1 },
  right: { r: 0, c: 1 },
};

const OPPOSITES = {
  up: "down",
  down: "up",
  left: "right",
  right: "left",
};

export function createGame({ rows = 20, cols = 20, rng = Math.random } = {}) {
  const start = { r: Math.floor(rows / 2), c: Math.floor(cols / 2) };
  const state = {
    rows,
    cols,
    snake: [start],
    direction: "right",
    nextDirection: "right",
    food: null,
    score: 0,
    gameOver: false,
    paused: false,
  };
  return placeFood(state, rng);
}

export function nextDirection(current, input) {
  if (!input || !DIRECTIONS[input]) return current;
  if (OPPOSITES[current] === input) return current;
  return input;
}

export function step(state, inputDirection, rng = Math.random) {
  if (state.gameOver || state.paused) return state;

  const direction = nextDirection(state.direction, inputDirection);
  const vector = DIRECTIONS[direction];
  const head = state.snake[0];
  const nextHead = { r: head.r + vector.r, c: head.c + vector.c };

  const outOfBounds =
    nextHead.r < 0 ||
    nextHead.c < 0 ||
    nextHead.r >= state.rows ||
    nextHead.c >= state.cols;

  if (outOfBounds) {
    return { ...state, direction, nextDirection: direction, gameOver: true };
  }

  const willGrow = state.food && cellsEqual(nextHead, state.food);
  const bodyToCheck = willGrow
    ? state.snake
    : state.snake.slice(0, state.snake.length - 1);

  if (bodyToCheck.some((cell) => cellsEqual(cell, nextHead))) {
    return { ...state, direction, nextDirection: direction, gameOver: true };
  }

  const newSnake = [nextHead, ...state.snake];
  if (!willGrow) {
    newSnake.pop();
  }

  const nextState = {
    ...state,
    snake: newSnake,
    direction,
    nextDirection: direction,
    score: willGrow ? state.score + 1 : state.score,
  };

  if (willGrow) {
    return placeFood(nextState, rng);
  }

  return nextState;
}

export function togglePause(state) {
  if (state.gameOver) return state;
  return { ...state, paused: !state.paused };
}

export function resetGame(state, rng = Math.random) {
  return createGame({ rows: state.rows, cols: state.cols, rng });
}

export function placeFood(state, rng = Math.random) {
  const empties = getEmptyCells(state.rows, state.cols, state.snake);
  if (empties.length === 0) {
    return { ...state, food: null, gameOver: true };
  }
  const index = Math.floor(rng() * empties.length);
  return { ...state, food: empties[index] };
}

export function getEmptyCells(rows, cols, snake) {
  const occupied = new Set(snake.map((cell) => `${cell.r},${cell.c}`));
  const empties = [];
  for (let r = 0; r < rows; r += 1) {
    for (let c = 0; c < cols; c += 1) {
      const key = `${r},${c}`;
      if (!occupied.has(key)) {
        empties.push({ r, c });
      }
    }
  }
  return empties;
}

export function cellsEqual(a, b) {
  return a && b && a.r === b.r && a.c === b.c;
}
