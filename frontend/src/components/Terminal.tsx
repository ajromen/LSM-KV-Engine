import {useEffect, useRef, useState} from "react";

type Entry = {
    id: number;
    command: string;
    output: string;
    status: "pending" | "ok" | "error";
    className?: string;
};

const API_URL = import.meta.env.VITE_API_URL ?? "";

const outputColor: Record<Entry["status"], string> = {
    ok: "text-blue-400",
    error: "text-red-400",
    pending: "text-zinc-500",
};

const banner = " \n██▓      ██████  ███▄ ▄███▓ ██ ▄█▀██▒   █▓▓█████  ███▄    █   ▄████  ██▓ ███▄    █ ▓█████ \n▓██▒    ▒██    ▒ ▓██▒▀█▀ ██▒ ██▄█▒▓██░   █▒▓█   ▀  ██ ▀█   █  ██▒ ▀█▒▓██▒ ██ ▀█   █ ▓█   ▀ \n▒██░    ░ ▓██▄   ▓██    ▓██░▓███▄░ ▓██  █▒░▒███   ▓██  ▀█ ██▒▒██░▄▄▄░▒██▒▓██  ▀█ ██▒▒███   \n▒██░      ▒   ██▒▒██    ▒██ ▓██ █▄  ▒██ █░░▒▓█  ▄ ▓██▒  ▐▌██▒░▓█  ██▓░██░▓██▒  ▐▌██▒▒▓█  ▄ \n░██████▒▒██████▒▒▒██▒   ░██▒▒██▒ █▄  ▒▀█░  ░▒████▒▒██░   ▓██░░▒▓███▀▒░██░▒██░   ▓██░░▒████▒\n░ ▒░▓  ░▒ ▒▓▒ ▒ ░░ ▒░   ░  ░▒ ▒▒ ▓▒  ░ ▐░  ░░ ▒░ ░░ ▒░   ▒ ▒  ░▒   ▒ ░▓  ░ ▒░   ▒ ▒ ░░ ▒░ ░\n░ ░ ▒  ░░ ░▒  ░ ░░  ░      ░░ ░▒ ▒░  ░ ░░   ░ ░  ░░ ░░   ░ ▒░  ░   ░  ▒ ░░ ░░   ░ ▒░ ░ ░  ░\n  ░ ░   ░  ░  ░  ░      ░   ░ ░░ ░     ░░     ░      ░   ░ ░ ░ ░   ░  ▒ ░   ░   ░ ░    ░   \n    ░  ░      ░         ░   ░  ░        ░     ░            ░       ░  ░           ░    ░   \n"


export function Terminal() {
    const [entries, setEntries] = useState<Entry[]>([
        {
            id: -2,
            command: "",
            output: "To see all commands run 'help'",
            status: "ok",
            className: "text-gray-600 overflow-x-auto",
        },
        {
            id: -1,
            command: "",
            output: banner,
            status: "ok",
            className: "text-blue-400 leading-[1.3] whitespace-pre overflow-x-auto",
        },
    ]);
    const [input, setInput] = useState("");
    const [busy, setBusy] = useState(false);

    const [cmdHistory, setCmdHistory] = useState<string[]>([]);
    const [historyIdx, setHistoryIdx] = useState(0);

    const inputRef = useRef<HTMLInputElement>(null);
    const bottomRef = useRef<HTMLDivElement>(null);
    const nextId = useRef(0);


    useEffect(() => {
        bottomRef.current?.scrollIntoView({block: "end"});
    }, [entries, busy, input]);

    useEffect(() => {
        fetch(`${API_URL}/healthz`, {mode: "no-cors"}).catch(() => {
        });
    }, []);


    useEffect(() => {
        if (!busy) inputRef.current?.focus();
    }, [busy]);

    function previousCommand() {
        if (cmdHistory.length === 0) return;
        const idx = Math.max(historyIdx - 1, 0);
        setHistoryIdx(idx);
        setInput(cmdHistory[idx]);
    }

    function nextCommand() {
        if (cmdHistory.length === 0) return;
        const idx = Math.min(historyIdx + 1, cmdHistory.length);
        setHistoryIdx(idx);
        setInput(idx === cmdHistory.length ? "" : cmdHistory[idx]);
    }

    function updateEntry(id: number, patch: Partial<Entry>) {
        setEntries(prev => prev.map(e => (e.id === id ? {...e, ...patch} : e)));
    }

    async function runCommand(raw: string) {
        const command = raw.trim();
        if (!command) return;

        const newHistory =
            cmdHistory[cmdHistory.length - 1] === command
                ? cmdHistory
                : [...cmdHistory, command];
        setCmdHistory(newHistory);
        setHistoryIdx(newHistory.length);
        setInput("");

        const lower = command.toLowerCase();
        if (lower === "clear") {
            setEntries([]);
            return;
        }

        const id = nextId.current++;

        setEntries(prev => [...prev, {id, command, output: "", status: "pending"}]);
        setBusy(true);

        try {
            const res = await fetch(`${API_URL}/api/command`, {
                method: "POST",
                headers: {"Content-Type": "application/json"},
                body: JSON.stringify({command}),
            });
            const text = await res.text();
            updateEntry(id, {output: text, status: res.ok ? "ok" : "error"});
        } catch {
            updateEntry(id, {
                output: "Error: backend isn't available.",
                status: "error",
            });
        } finally {
            setBusy(false);
        }
    }

    function onKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
        switch (e.key) {
            case "Enter":
                void runCommand(input);
                break;
            case "ArrowUp":
                e.preventDefault();
                previousCommand();
                break;
            case "ArrowDown":
                e.preventDefault();
                nextCommand();
                break;
            case "l":
                if (e.ctrlKey) {
                    e.preventDefault();
                    setEntries([]);
                }
                break;
        }
    }

    return (
        <div className="h-screen overflow-y-auto bg-[#0d1117] p-4 font-mono text-sm leading-relaxed text-zinc-300"
             onClick={() => inputRef.current?.focus()}>
            {entries.map(e => (
                <div key={e.id}>
                    {e.command && (
                        <div>
                            <span className="mr-2 select-none text-blue-400">&gt;</span>
                            {e.command}
                        </div>
                    )}
                    <pre className={`mb-2 font-[inherit] ${
                        e.className ?? `whitespace-pre-wrap break-words ${outputColor[e.status]}`
                    }`}
                    >
                        {e.status === "pending" ? "..." : e.output}
                    </pre>
                </div>
            ))}
            {!busy && (
                <div className="flex items-center">
                    <span className="mr-2 select-none text-blue-400">&gt;</span>
                    <input
                        ref={inputRef}
                        value={input}
                        onChange={e => setInput(e.target.value)}
                        onKeyDown={onKeyDown}
                        autoFocus
                        spellCheck={false}
                        autoComplete="off"
                        autoCapitalize="off"
                        className="flex-1 bg-transparent font-[inherit] text-inherit caret-zinc-300 outline-none"
                    />
                </div>
            )}

            <div ref={bottomRef}/>
        </div>
    );
}