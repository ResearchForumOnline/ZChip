"""Two software execution units. No device driver or remote service."""
import ctypes as ct
import json
import queue
import os
import time
import threading
from contextlib import contextmanager
from functools import lru_cache
from pathlib import Path


LAYOUTS = ('halves', 'stripes', 'spiral', 'mirror')


@lru_cache(maxsize=1)
def rings():
    table = json.loads(Path(__file__).with_name('spiral.json').read_bytes())
    if len(table) != 20 or any(sorted(r) != [0,1,2,3] for r in table):
        raise ValueError('Invalid ZMath lane map')
    return tuple(tuple(r) for r in table)


def assignment(layout, count):
    """A complete row tile has one owner. No cross-unit reductions."""
    if not 1 <= count <= 200 or layout not in LAYOUTS:
        raise ValueError('Invalid projection layout')
    if layout == 'halves':
        return bytes(1 if i < (count+1)//2 else 2 for i in range(count))
    if layout == 'stripes':
        return bytes(1+i%2 for i in range(count))
    plan = rings()
    result = []
    for i in range(count):
        r, arm = divmod(i, 4)
        bank = plan[r % len(plan)][arm]
        if layout == 'mirror':
            bank = (-bank) % 4
        # Opposite banks always go to different units.
        result.append(1+bank//2)
    return bytes(result)


class _Unit(threading.Thread):
    """Process the other half of a command. The caller owns the first half."""
    def __init__(self):
        super().__init__(name='ZChip-2', daemon=True)
        self.commands = queue.SimpleQueue()
        self.start()

    def run(self):
        while True:
            packet = self.commands.get()
            if packet is None:
                return
            response, fn, args = packet
            try:
                result = (True, fn(*args))
            except BaseException as exc:
                result = (False, exc)
            response.put(result)
            del packet, response, result, fn, args


class Pair:
    """The caller and one worker compute disjoint rows with private scratchpads."""
    def __init__(self, layout='spiral'):
        if layout not in LAYOUTS:
            raise ValueError('Invalid layout')
        self.layout = layout
        self.lock = threading.Lock()
        self.maps = {}
        self.caller = None
        self.worker = _Unit()

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.close()

    def _check_owner(self):
        current = threading.current_thread()
        if current is self.worker or current is self.caller:
            raise RuntimeError('An execution unit cannot wait on itself')
        return current

    def close(self):
        self._check_owner()
        with self.lock:
            if self.worker is not None:
                self.worker.commands.put(None)
                self.worker.join()
                self.worker = None

    def execute(self, first, second):
        """Join both halves before propagating errors. Only one packet is in flight."""
        current = self._check_owner()
        for cmd in (first, second):
            if not (isinstance(cmd, tuple) and len(cmd) == 2 and callable(cmd[0])
                    and isinstance(cmd[1], tuple)):
                raise TypeError('Expected (callable, argument tuple)')
        with self.lock:
            if self.worker is None:
                raise RuntimeError('Execution units have been closed')
            self.caller = current
            try:
                # A per-command completion queue cannot deliver a stale result to a
                # later caller, even if an asynchronous interrupt breaks a wait.
                reply = queue.SimpleQueue()
                self.worker.commands.put((reply, second[0], second[1]))
                try:
                    result = first[0](*first[1])
                finally:
                    ok, value = reply.get()
                if not ok:
                    raise value
                return result, value
            finally:
                self.caller = None

    def project(self, model, op, x, w, b, y):
        rows = 8192//len(x)
        n = (len(y)+rows-1)//rows
        if n not in self.maps:
            self.maps[n] = (ct.c_uint8*n).from_buffer_copy(assignment(self.layout, n))
        raw = self.maps[n]
        # The native calls release the Python GIL. Inputs are immutable for
        # this command and every output row has a single writer.
        return self.execute(*((model.run, (op, x, w, b, y, raw, index, 0)) for index in (1,2)))


def available_cpus():
    """Respect the process affinity where the runtime exposes it."""
    if hasattr(os, 'sched_getaffinity'):
        try:
            return len(os.sched_getaffinity(0))
        except OSError:
            pass
    count = getattr(os, 'process_cpu_count', os.cpu_count)() or 1
    if os.name == 'nt':
        try:
            k32 = ct.WinDLL('kernel32', use_last_error=True)
            proc, system = ct.c_size_t(), ct.c_size_t()
            read_mask = k32.GetProcessAffinityMask
            read_mask.argtypes = (ct.c_void_p, ct.POINTER(ct.c_size_t), ct.POINTER(ct.c_size_t))
            read_mask.restype = ct.c_int
            if read_mask(ct.c_void_p(-1), ct.byref(proc), ct.byref(system)):
                return min(count, proc.value.bit_count() or 1)
        except (OSError, AttributeError):
            pass
    return count


def choose_units(model, pair, interference, *, independent=False):
    """Require exact output and local time saved before a dual-unit dispatch."""
    # Use one real feed-forward projection and a deterministic embedding.
    # Nothing is printed, logged, saved or sent to a service.
    weights = model.tensors['blocks.0.mlp.0.weight']
    bias = model.tensors.get('blocks.0.mlp.0.bias', model.zeros)
    block = ct.c_float * 256
    output = ct.c_float * 1024
    x = block.from_buffer_copy(model.tensors['tok.weight'])
    op = 10 if interference else 6
    serial, dual = output(), output()
    if independent:
        # Independent requests have two full outputs. Compare equal work.
        y = block.from_buffer_copy(model.tensors['tok.weight'], ct.sizeof(block))
        single_other, dual_other = output(), output()
        commands = ((model.run, (op, x, weights, bias, dual)),
                    (model.run, (op, y, weights, bias, dual_other)))
    wins = 0
    for trial in range(4):
        order = (0,1) if trial%2 == 0 else (1,0)
        times = [0,0]
        for mode in order:
            now = time.perf_counter_ns()
            if mode:
                if independent:
                    pair.execute(*commands)
                else:
                    pair.project(model, op, x, weights, bias, dual)
            else:
                model.run(op, x, weights, bias, serial)
                if independent:
                    model.run(op, y, weights, bias, single_other)
            times[mode] = time.perf_counter_ns()-now
        if bytes(serial) != bytes(dual) or (independent and bytes(single_other) != bytes(dual_other)):
            return False
        if trial and times[1] * 10 < times[0] * 9:
            wins += 1
    return wins >= 2


@contextmanager
def dispatch(model, count, layout, interference, *, independent=False):
    """Select once, then reuse the execution units for the current invocation."""
    if layout not in LAYOUTS:
        raise ValueError('Invalid projection layout')
    if count not in ('auto', '1', '2'):
        raise ValueError('Expected auto, 1 or 2 chips')
    if count == '1' or (count == 'auto' and available_cpus() < 2):
        yield None
        return
    try:
        pair = Pair(layout)
    except (RuntimeError, OSError):
        if count != 'auto':
            raise
        yield None
        return
    with pair:
        if count == 'auto' and not choose_units(model, pair, interference, independent=independent):
            pair.close()
            yield None
        else:
            yield pair
