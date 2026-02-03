import {
  createGame,
  step,
  togglePause,
  resetGame,
  DIRECTIONS,
} from "./logic.js";

const rows = 20;
const cols = 20;
const tickMs = 140;

const canvas = document.getElementById("board");
const ctx = canvas.getContext("2d");
const overlay = document.getElementById("overlay");
const scoreValue = document.getElementById("scoreValue");
const highScoreValue = document.getElementById("highScoreValue");
const pauseBtn = document.getElementById("pauseBtn");
const restartBtn = document.getElementById("restartBtn");

let queuedDirection = null;
let state = createGame({ rows, cols });
let highScore = Number(localStorage.getItem("snake-high") || 0);
let cellSize = 20;
let dpr = window.devicePixelRatio || 1;

function syncCanvasSize() {
  const size = canvas.clientWidth;
  dpr = window.devicePixelRatio || 1;
  canvas.width = size * dpr;
  canvas.height = size * dpr;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  cellSize = size / cols;
}

function drawCell(cell, color, inset = 0.12) {
  const padding = cellSize * inset;
  ctx.fillStyle = color;
  ctx.fillRect(
    cell.c * cellSize + padding,
    cell.r * cellSize + padding,
    cellSize - padding * 2,
    cellSize - padding * 2
  );
}

function render() {
  syncCanvasSize();
  ctx.clearRect(0, 0, canvas.width, canvas.height);

  drawGrid();

  state.snake.forEach((cell, index) => {
    const color = index === 0 ? "#1f1b16" : "#3a332c";
    drawCell(cell, color, 0.08);
  });

  if (state.food) {
    drawCell(state.food, "#cc4b2f", 0.2);
  }

  scoreValue.textContent = String(state.score);
  if (state.score > highScore) {
    highScore = state.score;
    localStorage.setItem("snake-high", String(highScore));
  }
  highScoreValue.textContent = String(highScore);

  if (state.gameOver) {
    overlay.textContent = `Game Over. Score: ${state.score}. Press R to restart.`;
    overlay.classList.add("visible");
  } else if (state.paused) {
    overlay.textContent = "Paused. Press Space to resume.";
    overlay.classList.add("visible");
  } else {
    overlay.textContent = "";
    overlay.classList.remove("visible");
  }

  pauseBtn.textContent = state.paused ? "Resume" : "Pause";
}

function drawGrid() {
  ctx.save();
  ctx.strokeStyle = "#ded7ca";
  ctx.lineWidth = 1;
  ctx.beginPath();

  for (let r = 0; r <= rows; r += 1) {
    const y = r * cellSize + 0.5;
    ctx.moveTo(0, y);
    ctx.lineTo(cols * cellSize, y);
  }

  for (let c = 0; c <= cols; c += 1) {
    const x = c * cellSize + 0.5;
    ctx.moveTo(x, 0);
    ctx.lineTo(x, rows * cellSize);
  }

  ctx.stroke();
  ctx.restore();
}

function queueDirection(direction) {
  if (!DIRECTIONS[direction]) return;
  queuedDirection = direction;
}

function tick() {
  state = step(state, queuedDirection);
  queuedDirection = null;
  render();
}

function handleKey(event) {
  const key = event.key.toLowerCase();
  const mapping = {
    arrowup: "up",
    arrowdown: "down",
    arrowleft: "left",
    arrowright: "right",
    w: "up",
    s: "down",
    a: "left",
    d: "right",
  };

  if (mapping[key]) {
    event.preventDefault();
    queueDirection(mapping[key]);
    return;
  }

  if (key === " ") {
    event.preventDefault();
    state = togglePause(state);
    render();
  }

  if (key === "r") {
    event.preventDefault();
    state = resetGame(state);
    render();
  }
}

function setupControls() {
  document.addEventListener("keydown", handleKey);

  document.querySelectorAll("button[data-dir]").forEach((button) => {
    button.addEventListener("click", () => {
      queueDirection(button.dataset.dir);
    });
  });

  pauseBtn.addEventListener("click", () => {
    state = togglePause(state);
    render();
  });

  restartBtn.addEventListener("click", () => {
    state = resetGame(state);
    render();
  });

  window.addEventListener("resize", render);
}

setupControls();
render();
setInterval(tick, tickMs);
