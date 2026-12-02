import re
from urllib.parse import urlsplit

from django import forms
from django.conf import settings
from django.contrib.auth.forms import UserCreationForm
from django.core.exceptions import ValidationError
from django.core.validators import URLValidator
from django.utils import timezone

from .models import Link
from .utils import CODIGOS_RESERVADOS, PADRAO_CODIGO

ESQUEMAS_PERMITIDOS = ("http", "https")
ESQUEMAS_PERIGOSOS = {"javascript", "data", "vbscript", "file", "blob", "about", "filesystem"}

_ESQUEMA = re.compile(r"^([a-z][a-z0-9+.\-]*):", re.IGNORECASE)
# Navegadores ignoram espaços e caracteres de controle dentro do esquema
# ("java\tscript:"), então eles são removidos antes de inspecionar.
_CONTROLE = re.compile(r"[\x00-\x20\x7f]")


def normalizar_url(valor: str) -> str:
    """Valida e normaliza a URL de destino. Levanta ValidationError se for inválida."""
    valor = (valor or "").strip()
    if not valor:
        raise ValidationError("Informe a URL de destino.")

    compacto = _CONTROLE.sub("", valor)
    achado = _ESQUEMA.match(compacto)
    if achado:
        esquema = achado.group(1).lower()
        if esquema in ESQUEMAS_PERIGOSOS:
            raise ValidationError(
                "Endereços do tipo “%(esquema)s:” são bloqueados por segurança.",
                code="esquema_perigoso",
                params={"esquema": esquema},
            )
        if esquema not in ESQUEMAS_PERMITIDOS and compacto[len(esquema) + 1 : len(esquema) + 3] == "//":
            raise ValidationError("Só aceitamos links que começam com http:// ou https://.", code="esquema")
        if esquema not in ESQUEMAS_PERMITIDOS and "." not in esquema:
            # "mailto:", "tel:", "ftp:" etc. Algo como "exemplo.com:8080" cai no próximo bloco.
            raise ValidationError("Só aceitamos links que começam com http:// ou https://.", code="esquema")
    if not re.match(r"^https?://", valor, re.IGNORECASE):
        valor = "https://" + valor.lstrip("/")

    URLValidator(schemes=list(ESQUEMAS_PERMITIDOS), message="Essa URL não parece válida.")(valor)

    host_destino = (urlsplit(valor).hostname or "").lower()
    host_encurta = (urlsplit(settings.ENCURTA_URL_BASE).hostname or "").lower()
    porta_destino = urlsplit(valor).port
    porta_encurta = urlsplit(settings.ENCURTA_URL_BASE).port
    if host_destino and host_destino == host_encurta and porta_destino == porta_encurta:
        raise ValidationError("Não dá para encurtar um link que já é do Encurta (isso criaria um laço).")
    return valor


class LinkForm(forms.ModelForm):
    url_destino = forms.CharField(
        label="URL de destino",
        max_length=2048,
        widget=forms.TextInput(attrs={"placeholder": "https://exemplo.com.br/pagina-bem-comprida", "autofocus": True, "inputmode": "url"}),
    )
    codigo = forms.CharField(
        label="Código personalizado",
        required=False,
        max_length=32,
        help_text="Opcional. De 3 a 32 caracteres: letras, números, “-” e “_”. Em branco, geramos um aleatório.",
        widget=forms.TextInput(attrs={"placeholder": "minha-campanha", "autocomplete": "off", "spellcheck": "false"}),
    )
    titulo = forms.CharField(
        label="Título",
        required=False,
        max_length=120,
        help_text="Só para você se organizar no painel.",
        widget=forms.TextInput(attrs={"placeholder": "Campanha de dezembro"}),
    )
    expira_em = forms.DateTimeField(
        label="Expira em",
        required=False,
        input_formats=["%Y-%m-%dT%H:%M", "%Y-%m-%d %H:%M", "%d/%m/%Y %H:%M"],
        help_text="Opcional. Depois dessa data o link responde “expirado”.",
        widget=forms.DateTimeInput(attrs={"type": "datetime-local"}, format="%Y-%m-%dT%H:%M"),
    )

    class Meta:
        model = Link
        fields = ["url_destino", "codigo", "titulo", "expira_em"]

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        if self.instance.pk:
            # Trocar o código quebraria quem já recebeu o link.
            del self.fields["codigo"]

    def clean_url_destino(self):
        return normalizar_url(self.cleaned_data.get("url_destino", ""))

    def clean_codigo(self):
        codigo = (self.cleaned_data.get("codigo") or "").strip()
        if not codigo:
            return ""
        if not PADRAO_CODIGO.match(codigo):
            raise ValidationError("Use de 3 a 32 caracteres: letras sem acento, números, “-” ou “_”.")
        if codigo.lower() in CODIGOS_RESERVADOS:
            raise ValidationError("Esse código é reservado pelo sistema. Escolha outro.")
        if Link.objects.filter(codigo=codigo).exclude(pk=self.instance.pk).exists():
            raise ValidationError("Esse código já está em uso. Escolha outro.")
        return codigo

    def clean_expira_em(self):
        expira = self.cleaned_data.get("expira_em")
        if expira and expira <= timezone.now():
            raise ValidationError("A data de expiração precisa estar no futuro.")
        return expira


class CadastroForm(UserCreationForm):
    email = forms.EmailField(label="E-mail", required=False, help_text="Opcional.")

    class Meta(UserCreationForm.Meta):
        fields = ("username", "email")
