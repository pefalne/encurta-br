"""
Modelos do painel.

ATENÇÃO: as tabelas "links" e "cliques" também são lidas e escritas pelo
redirecionador em Go (redirecionador/internal/postgres/repositorio.go).
Os nomes de tabela são fixados com db_table e as colunas usadas lá são:

    links:   id, codigo, url_destino, ativo, expira_em
    cliques: link_id, criado_em, referer, user_agent, pais

Mudou algum desses nomes? Mude no Go também.
"""
from django.conf import settings
from django.db import models
from django.db.models.functions import Now
from django.utils import timezone


class Link(models.Model):
    usuario = models.ForeignKey(
        settings.AUTH_USER_MODEL,
        on_delete=models.CASCADE,
        related_name="links",
        verbose_name="usuário",
    )
    codigo = models.CharField("código", max_length=32, unique=True)
    url_destino = models.URLField("URL de destino", max_length=2048)
    titulo = models.CharField("título", max_length=120, blank=True)
    ativo = models.BooleanField("ativo", default=True, db_default=True)
    expira_em = models.DateTimeField("expira em", null=True, blank=True)
    criado_em = models.DateTimeField("criado em", default=timezone.now, db_default=Now())
    atualizado_em = models.DateTimeField("atualizado em", auto_now=True)

    class Meta:
        db_table = "links"
        ordering = ["-criado_em", "-id"]
        verbose_name = "link"
        verbose_name_plural = "links"

    def __str__(self) -> str:
        return f"{self.codigo} → {self.url_destino}"

    @property
    def url_curta(self) -> str:
        return f"{settings.ENCURTA_URL_BASE}/{self.codigo}"

    def expirado(self, agora=None) -> bool:
        agora = agora or timezone.now()
        return self.expira_em is not None and self.expira_em <= agora

    @property
    def situacao(self) -> str:
        """'ativo', 'desativado' ou 'expirado' — o mesmo critério do redirecionador."""
        if not self.ativo:
            return "desativado"
        if self.expirado():
            return "expirado"
        return "ativo"


class Clique(models.Model):
    link = models.ForeignKey(Link, on_delete=models.CASCADE, related_name="cliques")
    criado_em = models.DateTimeField("quando", default=timezone.now, db_default=Now())
    referer = models.TextField("origem (referer)", blank=True, default="", db_default="")
    user_agent = models.TextField("user-agent", blank=True, default="", db_default="")
    pais = models.CharField("país", max_length=2, blank=True, default="", db_default="")

    class Meta:
        db_table = "cliques"
        ordering = ["-criado_em"]
        indexes = [models.Index(fields=["link", "criado_em"], name="cliques_link_data_idx")]
        verbose_name = "clique"
        verbose_name_plural = "cliques"

    def __str__(self) -> str:
        return f"Clique em {self.link.codigo} ({self.criado_em:%d/%m/%Y %H:%M})"
