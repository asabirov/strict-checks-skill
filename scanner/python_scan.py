import ast
import io
import json
import sys
import tokenize

TOOL_WORDS = {"command", "group", "callback", "tool", "prompt", "resource"}


def docstring_of(body):
    if (
        body
        and isinstance(body[0], ast.Expr)
        and isinstance(body[0].value, ast.Constant)
        and isinstance(body[0].value.value, str)
    ):
        return body[0]
    return None


def decorator_word(node):
    if isinstance(node, ast.Call):
        node = node.func
    if isinstance(node, ast.Attribute):
        return node.attr
    if isinstance(node, ast.Name):
        return node.id
    return None


def tool_decorated(node):
    return any(decorator_word(d) in TOOL_WORDS for d in node.decorator_list)


def uses_module_doc(tree):
    for node in ast.walk(tree):
        if isinstance(node, ast.Name) and node.id == "__doc__":
            return True
        if isinstance(node, ast.Attribute) and node.attr == "__doc__":
            return True
    return False


def scan(data):
    try:
        tree = ast.parse(data)
    except SyntaxError as exc:
        return None, {"line": exc.lineno if exc.lineno else 1, "msg": exc.msg or str(exc)}
    events = []
    try:
        for tok in tokenize.tokenize(io.BytesIO(data).readline):
            if tok.type == tokenize.COMMENT:
                row, col = tok.start
                if tok.line[:col].strip() == "":
                    events.append({"kind": "comment", "line": row, "text": tok.string})
    except (tokenize.TokenError, IndentationError, SyntaxError) as exc:
        line = 1
        if isinstance(exc, tokenize.TokenError) and exc.args and len(exc.args) > 1:
            line = exc.args[1][0]
        return None, {"line": line, "msg": str(exc)}
    module_doc = docstring_of(tree.body)
    if module_doc is not None and not uses_module_doc(tree):
        events.append(docstring_event(module_doc))
    for node in ast.walk(tree):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            doc = docstring_of(node.body)
            if doc is not None and not tool_decorated(node):
                events.append(docstring_event(doc))
        elif isinstance(node, ast.ClassDef):
            doc = docstring_of(node.body)
            if doc is not None:
                events.append(docstring_event(doc))
    events.sort(key=lambda e: e["line"] if "line" in e else e["start"])
    return events, None


def docstring_event(node):
    return {
        "kind": "docstring",
        "start": node.lineno,
        "end": node.end_lineno,
        "value": node.value.value,
    }


def main():
    paths = json.loads(sys.argv[1])
    results = []
    for path in paths:
        try:
            with open(path, "rb") as handle:
                data = handle.read()
        except OSError as exc:
            results.append({"path": path, "events": [], "error": {"line": 1, "msg": str(exc)}})
            continue
        events, error = scan(data)
        results.append({"path": path, "events": events, "error": error})
    json.dump({"results": results}, sys.stdout)


if __name__ == "__main__":
    main()
