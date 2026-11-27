# Генерирует выдуманную книгу для теста читателя xls
import sys
from xml.sax.saxutils import escape as _e
def escape(s): return _e(s, {"\"": "&quot;"})
def cell(v):
    if v is None: return '<table:table-cell/>'
    if isinstance(v, tuple):  # формула
        f, t, val = v
        if t == 'float':
            return f'<table:table-cell table:formula="of:={escape(f)}" office:value-type="float" office:value="{val}"><text:p>{val}</text:p></table:table-cell>'
        return f'<table:table-cell table:formula="of:={escape(f)}" office:value-type="string" office:string-value="{escape(val)}"><text:p>{escape(val)}</text:p></table:table-cell>'
    if isinstance(v, (int, float)):
        return f'<table:table-cell office:value-type="float" office:value="{v}"><text:p>{v}</text:p></table:table-cell>'
    return f'<table:table-cell office:value-type="string"><text:p>{escape(v)}</text:p></table:table-cell>'
rows = [
    ["Привет, мир", "Latin", 42, -7, 0.059518, None, -4620],
    [None, None, None],
    ["Формула", ("[.C1]+[.D1]", "float", 35), ("\"ито\"&\"го\"", "string", "итого"), 1234567.891, 0.5, 100.25, -0.001],
    ["Ёлка ё", "21+1", "-4+0", "0+-5", "ЭТФ АТ  -23-1б"],
]
# много длинных строк, чтобы SST разошёлся по записям CONTINUE
for i in range(300):
    rows.append([f"Длинная строка номер {i} " + "щ" * (i % 50), f"latin string {i} " + "x" * (i % 70)])
rows.append(["Последняя", "конец"])
sheet = ''.join('<table:table-row>' + ''.join(cell(v) for v in r) + '</table:table-row>' for r in rows)
print(f'''<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2" office:version="1.2" office:mimetype="application/vnd.oasis.opendocument.spreadsheet">
<office:body><office:spreadsheet>
<table:table table:name="Page 1">{sheet}</table:table>
<table:table table:name="Второй"><table:table-row>{cell("не первый")}</table:table-row></table:table>
</office:spreadsheet></office:body></office:document>''')
