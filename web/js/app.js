(function () {
  const state = {
    token: localStorage.getItem("mc_token") || "",
    playerId: localStorage.getItem("mc_pid") || "",
    nickname: localStorage.getItem("mc_nick") || "",
    avatar: localStorage.getItem("mc_avatar") || "avatar1",
    ws: null,
    seq: 1,
    roomId: "",
    stools: [],
    players: [],
    selectedAvatar: "avatar1",
    canGrab: false,
    inLobby: false,
    hbTimer: null,
    hbWatch: null,
    lastHbAt: 0,
    reconnectTimer: null,
    intentionalClose: false,
  };

  const HB_INTERVAL_MS = 20000;
  const HB_TIMEOUT_MS = 50000;
  const RECONNECT_DELAY_MS = 1500;

  const $ = (id) => document.getElementById(id);
  const views = ["login", "char", "lobby", "match", "game", "result"];

  function show(name) {
    views.forEach((v) => {
      const el = $("view-" + v);
      if (el) el.classList.toggle("active", v === name);
    });
    if (name === "lobby") loadLeaderboard(state.lbType || "grabs");
  }

  async function apiGet(path, auth) {
    const headers = {};
    if (auth && state.token) headers.Authorization = "Bearer " + state.token;
    const res = await fetch(path, { method: "GET", headers });
    return res.json();
  }

  async function api(path, body, auth) {
    const headers = { "Content-Type": "application/json" };
    if (auth && state.token) headers.Authorization = "Bearer " + state.token;
    const res = await fetch(path, { method: "POST", headers, body: JSON.stringify(body) });
    return res.json();
  }

  function saveSession(data) {
    state.token = data.token;
    state.playerId = data.player_id;
    localStorage.setItem("mc_token", state.token);
    localStorage.setItem("mc_pid", state.playerId);
    if (data.nickname) {
      state.nickname = data.nickname;
      localStorage.setItem("mc_nick", data.nickname);
    }
    if (data.avatar) {
      state.avatar = data.avatar;
      localStorage.setItem("mc_avatar", data.avatar);
    }
  }

  function clearSession() {
    stopHeartbeat();
    state.intentionalClose = true;
    if (state.reconnectTimer) {
      clearTimeout(state.reconnectTimer);
      state.reconnectTimer = null;
    }
    if (state.ws) {
      try { state.ws.close(); } catch (_) {}
      state.ws = null;
    }
    state.token = "";
    state.playerId = "";
    state.nickname = "";
    state.avatar = "avatar1";
    localStorage.removeItem("mc_token");
    localStorage.removeItem("mc_pid");
    localStorage.removeItem("mc_nick");
    localStorage.removeItem("mc_avatar");
    resetRoomUI();
  }

  function stopHeartbeat() {
    if (state.hbTimer) {
      clearInterval(state.hbTimer);
      state.hbTimer = null;
    }
    if (state.hbWatch) {
      clearInterval(state.hbWatch);
      state.hbWatch = null;
    }
  }

  function startHeartbeat() {
    stopHeartbeat();
    state.lastHbAt = Date.now();
    state.hbTimer = setInterval(() => {
      if (!state.ws || state.ws.readyState !== 1) return;
      send(CMD.HEARTBEAT_REQ, {});
    }, HB_INTERVAL_MS);
    state.hbWatch = setInterval(() => {
      if (!state.token || state.intentionalClose) return;
      if (!state.lastHbAt) return;
      if (Date.now() - state.lastHbAt > HB_TIMEOUT_MS) {
        try { state.ws && state.ws.close(); } catch (_) {}
      }
    }, 5000);
  }

  function scheduleReconnect() {
    if (state.intentionalClose || !state.token) return;
    if (state.reconnectTimer) return;
    state.reconnectTimer = setTimeout(() => {
      state.reconnectTimer = null;
      connectWS();
    }, RECONNECT_DELAY_MS);
  }

  function connectWS() {
    if (!state.token) return;
    if (state.ws && state.ws.readyState === 1) return;
    if (state.ws && state.ws.readyState === 0) return;
    state.intentionalClose = false;
    const proto = location.protocol === "https:" ? "wss" : "ws";
    const ws = new WebSocket(`${proto}://${location.host}/ws?token=${encodeURIComponent(state.token)}`);
    state.ws = ws;
    ws.onopen = () => {
      state.lastHbAt = Date.now();
      startHeartbeat();
    };
    ws.onmessage = (ev) => {
      let msg;
      try { msg = JSON.parse(ev.data); } catch { return; }
      onMessage(msg);
    };
    ws.onclose = () => {
      state.ws = null;
      stopHeartbeat();
      scheduleReconnect();
    };
    ws.onerror = () => {
      try { ws.close(); } catch (_) {}
    };
  }

  async function logout() {
    if (state.token) {
      try { await api("/api/v1/logout", {}, true); } catch (_) {}
    }
    clearSession();
    show("login");
  }

  function waitForWS(timeoutMs) {
    const limit = timeoutMs || 3000;
    return new Promise((resolve) => {
      const start = Date.now();
      const tick = () => {
        if (state.ws && state.ws.readyState === 1) {
          resolve(true);
          return;
        }
        if (Date.now() - start >= limit) {
          resolve(false);
          return;
        }
        setTimeout(tick, 50);
      };
      tick();
    });
  }

  function send(cmd, data) {
    if (!state.ws || state.ws.readyState !== 1) return;
    state.ws.send(JSON.stringify({ cmd, seq: state.seq++, data: data || {} }));
  }

  function onMessage(msg) {
    const data = typeof msg.data === "string" ? JSON.parse(msg.data || "{}") : (msg.data || {});
    switch (msg.cmd) {
      case CMD.AUTH_OK:
        state.lastHbAt = Date.now();
        break;
      case CMD.HEARTBEAT_RSP:
        state.lastHbAt = Date.now();
        break;
      case CMD.START_MATCH_RSP:
        if (msg.code !== 0) {
          const tip = matchErrorText(msg.msg);
          $("match-tip").textContent = tip;
          if (msg.msg && msg.msg.includes("already in room")) {
            $("match-tip").textContent = "你已在房间中，正在进入…";
          }
          return;
        }
        setMatchProgress(1, state.matchTarget || 4);
        $("match-tip").textContent = "正在寻找玩家…";
        break;
      case CMD.MATCH_UPDATE: {
        const target = data.target || state.matchTarget || 4;
        state.matchTarget = target;
        const cur = data.current || 0;
        const roomFull = data.filled_bot || (target > 0 && cur >= target);
        if (state.roomId) {
          if (data.filled_bot) $("game-status").textContent = "已匹配机器人，即将开局";
          break;
        }
        if (roomFull) {
          show("game");
          setLeaveButton(true);
          $("game-status").textContent = data.filled_bot
            ? "已匹配机器人，即将开局"
            : "满员！即将开始…";
          break;
        }
        if (cur > 0) {
          setMatchProgress(cur, target);
          $("match-tip").textContent = "";
        } else {
          $("match-tip").textContent = "正在进入房间…";
        }
        break;
      }
      case CMD.ROOM_CREATED:
      case CMD.ROOM_UPDATE:
        enterRoom(data);
        break;
      case CMD.LEAVE_ROOM_RSP:
        if (msg.code !== 0) {
          const el = document.querySelector(".view.active #game-status, .view.active #match-tip");
          if (el) el.textContent = msg.msg || "退出失败";
        }
        break;
      case CMD.COUNTDOWN:
        state.inLobby = false;
        if (data.room_id) state.roomId = data.room_id;
        show("game");
        setLeaveButton(true);
        showCountdown(data.seconds);
        setGrabButton(false, false);
        $("game-status").textContent = `第 ${data.round} 轮倒计时`;
        break;
      case CMD.ROUND_START:
        state.inLobby = false;
        show("game");
        setLeaveButton(true);
        hideCountdown();
        state.stools = data.stools || [];
        state.players = data.players || [];
        state.hasGrabbed = false;
        renderArena();
        renderPlayersBar();
        setGrabButton(true, true);
        $("game-status").textContent = "音乐停了！快点击开抢";
        break;
      case CMD.STOOL_TAKEN:
        markStoolTaken(data.stool_id, data.player_id);
        rushToStool(data.player_id, data.stool_id, true);
        break;
      case CMD.GRAB_STOOL_RSP:
        if (msg.code === 0 && data.ok) {
          state.hasGrabbed = true;
          setGrabButton(true, false);
          if (data.stool_id) {
            rushToStool(state.playerId, data.stool_id, true);
            markStoolTaken(data.stool_id, state.playerId);
          }
          $("game-status").textContent = "抢座成功！";
        } else {
          rushToStool(state.playerId, null, false);
          $("game-status").textContent = msg.msg || data.reason || "抢凳失败";
          if (state.canGrab && !state.hasGrabbed) {
            setGrabButton(true, true);
          }
        }
        break;
      case CMD.ROUND_RESULT:
        setGrabButton(false, false);
        (data.eliminated || []).forEach((p) => markOut(p.player_id));
        (data.survivors || []).forEach((p) => cheer(p.player_id));
        $("game-status").textContent = "本轮结算";
        break;
      case CMD.GAME_OVER:
        setLeaveButton(false);
        showResult(data.winner);
        break;
      default:
        if (msg.code && msg.code !== 0) {
          $("game-status").textContent = msg.msg || "错误";
        }
    }
  }

  function setMatchProgress(cur, target) {
    $("match-cur").textContent = String(cur);
    $("match-target").textContent = String(target);
  }

  function matchErrorText(msg) {
    if (!msg) return "匹配失败";
    if (msg.includes("already in room")) return "你已在房间中，请先退出房间再匹配";
    if (msg.includes("already matching")) return "已在匹配队列中";
    return msg;
  }

  function ensureLeftRoom() {
    send(CMD.LEAVE_ROOM_REQ, { room_id: state.roomId || "" });
    resetRoomUI();
  }

  function showCountdown(sec) {
    const el = $("countdown");
    el.textContent = String(sec);
    el.classList.remove("hidden");
    el.classList.toggle("urgent", sec <= 1);
    el.style.animation = "none";
    void el.offsetWidth;
    el.style.animation = "";
  }
  function hideCountdown() { $("countdown").classList.add("hidden"); }

  function setLeaveButton(visible) {
    const btn = $("btn-leave");
    if (!btn) return;
    btn.classList.toggle("hidden", !visible);
  }

  function resetRoomUI() {
    state.roomId = "";
    state.players = [];
    state.stools = [];
    state.inLobby = false;
    state.hasGrabbed = false;
    setLeaveButton(false);
    setGrabButton(false, false);
    $("arena").innerHTML = "";
    $("players-bar").innerHTML = "";
    $("game-status").textContent = "";
  }

  function applyRoomState(data) {
    if (data.room_id) state.roomId = data.room_id;
    state.players = data.players || [];
    renderPlayersBar();
    const cur = data.current != null ? data.current : state.players.length;
    const target = data.target || 4;
    const botCount = state.players.filter((p) => p.is_bot).length;
    if (cur < target) {
      state.inLobby = true;
      setLeaveButton(true);
      setGrabButton(false, false);
      let tip = `等待玩家 ${cur}/${target}，满员立即开始`;
      if (botCount > 0) {
        tip += `（${botCount} 个机器人已加入）`;
      } else if (cur < target) {
        tip += "，等待其他玩家或机器人…";
      }
      $("game-status").textContent = tip;
    } else {
      state.inLobby = false;
      setLeaveButton(true);
      $("game-status").textContent = "满员！即将开始…";
    }
  }

  function enterRoom(data) {
    applyRoomState(data);
    show("game");
    renderArena();
  }

  function leaveRoom() {
    send(CMD.LEAVE_ROOM_REQ, { room_id: state.roomId || "" });
    resetRoomUI();
    show("lobby");
  }

  function setGrabButton(visible, enabled) {
    state.canGrab = !!visible;
    const btn = $("btn-grab");
    if (!btn) return;
    btn.classList.toggle("hidden", !visible);
    btn.disabled = !enabled;
    btn.textContent = enabled ? "开抢！" : (state.hasGrabbed ? "已入座" : "开抢！");
  }

  function grabRandom() {
    if (!state.canGrab || state.hasGrabbed) return;
    setGrabButton(true, false);
    send(CMD.GRAB_STOOL_REQ, { room_id: state.roomId, stool_id: "" });
  }

  function renderPlayersBar() {
    const bar = $("players-bar");
    bar.innerHTML = "";
    state.players.forEach((p) => {
      const pill = document.createElement("div");
      pill.className = "pill" + (p.is_bot ? " bot" : "");
      pill.textContent = p.nickname;
      bar.appendChild(pill);
    });
  }

  function renderArena() {
    const arena = $("arena");
    arena.innerHTML = "";
    const n = state.stools.length;
    const cx = arena.clientWidth / 2 || 180;
    const cy = arena.clientHeight / 2 || 180;
    const r = Math.min(cx, cy) * 0.62;

    state.stools.forEach((id, i) => {
      const ang = (Math.PI * 2 * i) / n - Math.PI / 2;
      const x = cx + Math.cos(ang) * r;
      const y = cy + Math.sin(ang) * r;
      const s = document.createElement("div");
      s.className = "stool";
      s.dataset.id = id;
      s.style.left = x + "px";
      s.style.top = y + "px";
      s.textContent = i + 1;
      arena.appendChild(s);
    });

    state.players.forEach((p, i) => {
      const ang = (Math.PI * 2 * i) / state.players.length - Math.PI / 2;
      const x = cx + Math.cos(ang) * (r * 0.28);
      const y = cy + Math.sin(ang) * (r * 0.28);
      const t = document.createElement("div");
      t.className = "player-token" + (p.is_bot ? " bot" : "");
      t.id = "tok-" + p.player_id;
      t.style.left = x + "px";
      t.style.top = y + "px";
      t.textContent = (p.nickname || "?").slice(0, 2);
      arena.appendChild(t);
    });
  }

  function stoolPos(stoolId) {
    const el = document.querySelector(`.stool[data-id="${stoolId}"]`);
    if (!el) return null;
    return { left: el.style.left, top: el.style.top };
  }

  function rushToStool(playerId, stoolId, ok) {
    const tok = $("tok-" + playerId);
    if (!tok) return;
    if (ok === false) {
      tok.classList.remove("rush");
      tok.classList.add("fail");
      setTimeout(() => tok.classList.remove("fail"), 400);
      return;
    }
    if (stoolId) {
      const pos = stoolPos(stoolId);
      if (pos) {
        tok.classList.add("rush");
        tok.style.left = pos.left;
        tok.style.top = pos.top;
      }
    }
  }

  function markStoolTaken(stoolId, playerId) {
    const el = document.querySelector(`.stool[data-id="${stoolId}"]`);
    if (!el) return;
    el.classList.add("taken");
    if (playerId === state.playerId) el.classList.add("mine");
  }

  function markOut(playerId) {
    const tok = $("tok-" + playerId);
    if (tok) tok.classList.add("out");
  }
  function cheer(playerId) {
    const tok = $("tok-" + playerId);
    if (tok) {
      tok.classList.add("cheer");
      setTimeout(() => tok.classList.remove("cheer"), 500);
    }
  }

  function showResult(winner) {
    show("result");
    const name = (winner && winner.nickname) || "未知";
    const bot = winner && winner.is_bot ? "（机器人）" : "";
    $("winner-card").textContent = `🏆 ${name}${bot}`;
    $("result-title").textContent = winner && winner.player_id === state.playerId ? "你赢了！" : "游戏结束";
    state.roomId = "";
    state.inLobby = false;
  }

  async function loadLeaderboard(typ) {
    state.lbType = typ;
    document.querySelectorAll(".lb-tab").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.type === typ);
    });
    const list = $("lb-list");
    const myEl = $("lb-my");
    if (!list) return;
    list.innerHTML = "";
    if (myEl) myEl.textContent = "加载中…";
    try {
      const rsp = await apiGet(`/api/v1/leaderboard?type=${encodeURIComponent(typ)}&limit=10`, true);
      if (rsp.code !== 0) {
        if (myEl) myEl.textContent = rsp.msg || "排行榜加载失败";
        return;
      }
      const data = rsp.data || {};
      if (myEl) {
        if (data.my_rank) {
          myEl.textContent = `我的排名：第 ${data.my_rank} 名 · ${data.my_score || 0} 次`;
        } else {
          myEl.textContent = `我的成绩：${data.my_score || 0} 次`;
        }
      }
      const entries = data.entries || [];
      if (!entries.length) {
        const li = document.createElement("li");
        li.className = "lb-empty";
        li.textContent = "暂无记录，快去开一局吧";
        list.appendChild(li);
        return;
      }
      entries.forEach((e) => {
        const li = document.createElement("li");
        li.className = "lb-item" + (e.player_id === state.playerId ? " me" : "");
        const emoji = avatarEmojis[e.avatar] || "🙂";
        li.innerHTML =
          `<span class="lb-rank">${e.rank}</span>` +
          `<span class="lb-name">${emoji} ${e.nickname || "玩家"}</span>` +
          `<span class="lb-score">${e.score}</span>`;
        list.appendChild(li);
      });
    } catch (_) {
      if (myEl) myEl.textContent = "排行榜加载失败";
    }
  }

  // avatars
  const avatarEmojis = { avatar1: "🦊", avatar2: "🐯", avatar3: "🐼", avatar4: "🐸", avatar5: "🐧" };
  const avatarsEl = $("avatars");
  Object.keys(avatarEmojis).forEach((k) => {
    const d = document.createElement("div");
    d.className = "avatar" + (k === state.selectedAvatar ? " selected" : "");
    d.textContent = avatarEmojis[k];
    d.onclick = () => {
      state.selectedAvatar = k;
      [...avatarsEl.children].forEach((c) => c.classList.remove("selected"));
      d.classList.add("selected");
    };
    avatarsEl.appendChild(d);
  });

  $("login-form").onsubmit = async (e) => {
    e.preventDefault();
    $("login-error").textContent = "";
    const rsp = await api("/api/v1/login", {
      username: $("username").value.trim(),
      password: $("password").value,
    });
    if (rsp.code !== 0) {
      $("login-error").textContent = rsp.msg || "登录失败";
      return;
    }
    saveSession(rsp.data);
    if (rsp.data.has_character) {
      $("me-chip").textContent = `${avatarEmojis[state.avatar] || "🙂"} ${state.nickname}`;
      show("lobby");
      connectWS();
    } else {
      show("char");
    }
  };

  $("char-form").onsubmit = async (e) => {
    e.preventDefault();
    const rsp = await api("/api/v1/character", {
      nickname: $("nickname").value.trim(),
      avatar: state.selectedAvatar,
    }, true);
    if (rsp.code !== 0) {
      alert(rsp.msg || "创建失败");
      return;
    }
    state.nickname = rsp.data.nickname;
    state.avatar = rsp.data.avatar;
    localStorage.setItem("mc_nick", state.nickname);
    localStorage.setItem("mc_avatar", state.avatar);
    $("me-chip").textContent = `${avatarEmojis[state.avatar] || "🙂"} ${state.nickname}`;
    show("lobby");
    connectWS();
  };

  $("btn-match").onclick = async () => {
    connectWS();
    const connected = await waitForWS();
    if (!connected) {
      alert("连接未就绪，请稍后重试");
      return;
    }
    state.matchTarget = 4;
    setMatchProgress(1, state.matchTarget);
    $("match-tip").textContent = "正在寻找玩家…";
    show("match");
    send(CMD.START_MATCH_REQ, {});
  };
  $("btn-cancel").onclick = () => {
    send(CMD.CANCEL_MATCH_REQ, {});
    $("match-tip").textContent = "";
    show("lobby");
  };
  $("btn-grab").onclick = () => grabRandom();
  $("btn-leave").onclick = () => leaveRoom();
  $("btn-again").onclick = () => {
    ensureLeftRoom();
    show("lobby");
  };
  $("btn-logout").onclick = () => logout();
  document.querySelectorAll(".lb-tab").forEach((btn) => {
    btn.onclick = () => loadLeaderboard(btn.dataset.type);
  });

  // bootstrap
  if (state.token && state.nickname) {
    $("me-chip").textContent = `${avatarEmojis[state.avatar] || "🙂"} ${state.nickname}`;
    show("lobby");
    connectWS();
  } else if (state.token) {
    show("char");
  } else {
    show("login");
  }
})();
