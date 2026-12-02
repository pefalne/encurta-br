from django.contrib import admin
from django.db.models import Count

from .models import Clique, Link
from .utils import classificar_dispositivo


class CliqueInline(admin.TabularInline):
    model = Clique
    extra = 0
    max_num = 0
    can_delete = False
    fields = ("criado_em", "pais", "referer", "user_agent")
    readonly_fields = fields
    ordering = ("-criado_em",)
    show_change_link = True

    def get_queryset(self, request):
        # Mostra só os 20 mais recentes para a página não ficar pesada.
        qs = super().get_queryset(request)
        ids = list(qs.order_by("-criado_em").values_list("id", flat=True)[:20])
        return qs.filter(id__in=ids)


@admin.register(Link)
class LinkAdmin(admin.ModelAdmin):
    list_display = ("codigo", "titulo", "url_destino", "usuario", "ativo", "expira_em", "total_cliques", "criado_em")
    list_filter = ("ativo", "criado_em", "usuario")
    search_fields = ("codigo", "titulo", "url_destino", "usuario__username")
    list_editable = ("ativo",)
    readonly_fields = ("criado_em", "atualizado_em")
    autocomplete_fields = ("usuario",)
    date_hierarchy = "criado_em"
    inlines = [CliqueInline]

    def get_queryset(self, request):
        return super().get_queryset(request).annotate(_total=Count("cliques"))

    @admin.display(description="cliques", ordering="_total")
    def total_cliques(self, obj):
        return obj._total


@admin.register(Clique)
class CliqueAdmin(admin.ModelAdmin):
    list_display = ("criado_em", "link", "pais", "dispositivo", "referer")
    list_filter = ("pais", "criado_em")
    search_fields = ("link__codigo", "referer", "user_agent")
    list_select_related = ("link",)
    raw_id_fields = ("link",)
    date_hierarchy = "criado_em"

    @admin.display(description="dispositivo")
    def dispositivo(self, obj):
        return classificar_dispositivo(obj.user_agent)
