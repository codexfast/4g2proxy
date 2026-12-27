import sys
import zipfile

# uso: apk_pack.py BASE.apk OUT.apk ARQUIVO_ORIGEM= CAMINHO_NO_APK [ARQUIVO_ORIGEM= CAMINHO_NO_APK ...]
base, out = sys.argv[1], sys.argv[2]
pairs = sys.argv[3:]
with open(base, "rb") as fsrc, open(out, "wb") as fdst:
    fdst.write(fsrc.read())
with zipfile.ZipFile(out, "a", zipfile.ZIP_DEFLATED) as z:
    for i in range(0, len(pairs), 2):
        src, arc = pairs[i], pairs[i + 1]
        z.write(src, arc)
print("apk montado:", out)
