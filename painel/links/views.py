from datetime import timedelta

from django.contrib import messages
from django.contrib.auth import login
from django.contrib.auth.decorators import login_required
from django.db import IntegrityError, connection, transaction
from django.db.models import Count, Q
from django.http import HttpResponse, JsonResponse
from django.shortcuts import get_object_or_404, redirect, render
from django.utils import timezone
from django.views.decorators.http import require_POST

from . import estatisticas
from .forms import CadastroForm, LinkForm
from .models import Clique, Link
from .utils import gerar_codigo


def inicio(request):
    if request.user.is_authenticated:
        return redirect("painel")
    return render(request, "inicio.html")


def cadastro(request):
    if request.user.is_authenticated:
        return redirect("painel")
    form = CadastroForm(request.POST or None)
    if request.method == "POST" and form.is_valid():
        usuario = form.save()
        login(request, usuario)
        messages.success(request, "Conta criada. Bora encurtar o primeiro link?")
        return redirect("painel")
    return render(request, "registration/cadastro.html", {"form": form})


def saude(request):
    try:
        with connection.cursor() as cursor:
            cursor.execute("SELECT 1")
    except Exception:  # noqa: BLE001 - qualquer falha de banco deixa o serviço indisponível
        return JsonResponse({"status": "erro", "banco": "indisponivel"}, status=503)
    return JsonResponse({"status": "ok", "banco": "ok"})


@login_required
def painel(request):
    sete_dias = timezone.now() - timedelta(days=7)
    links = (
        Link.objects.filter(usuario=request.user)
        .annotate(
            total_cliques=Count("cliques"),
            cliques_7d=Count("cliques", filter=Q(cliques__criado_em__gte=sete_dias)),
        )
        .order_by("-criado_em", "-id")
    )
    busca = request.GET.get("q", "").strip()
    if busca:
        links = links.filter(Q(codigo__icontains=busca) | Q(url_destino__icontains=busca) | Q(titulo__icontains=busca))
    cliques_usuario = Clique.objects.filter(link__usuario=request.user)
    contexto = {
        "links": links,
        "busca": busca,
        "form": LinkForm(),
        "total_links": Link.objects.filter(usuario=request.user).count(),
        "total_cliques": cliques_usuario.count(),
        "cliques_semana": cliques_usuario.filter(criado_em__gte=sete_dias).count(),
    }
    return render(request, "links/painel.html", contexto)


def _salvar_com_codigo(form, usuario) -> Link:
    """Salva o link gerando código aleatório se preciso (com nova tentativa em caso de colisão)."""
    link = form.save(commit=False)
    link.usuario = usuario
    personalizado = bool(link.codigo)
    for _ in range(8):
        if not personalizado:
            link.codigo = gerar_codigo()
            if Link.objects.filter(codigo=link.codigo).exists():
                continue
        try:
            with transaction.atomic():
                link.save()
            return link
        except IntegrityError:
            if personalizado:
                raise
    raise IntegrityError("não foi possível gerar um código livre")


@login_required
def novo_link(request):
    form = LinkForm(request.POST or None)
    if request.method == "POST" and form.is_valid():
        try:
            link = _salvar_com_codigo(form, request.user)
        except IntegrityError:
            form.add_error("codigo", "Esse código acabou de ser usado por outra pessoa. Escolha outro.")
        else:
            messages.success(request, f"Link criado: {link.url_curta}")
            return redirect("detalhe_link", pk=link.pk)
    return render(request, "links/formulario.html", {"form": form, "titulo_pagina": "Novo link"})


@login_required
def detalhe_link(request, pk):
    link = get_object_or_404(Link, pk=pk, usuario=request.user)
    contexto = {"link": link, "estat": estatisticas.resumo(link)}
    return render(request, "links/detalhe.html", contexto)


@login_required
def editar_link(request, pk):
    link = get_object_or_404(Link, pk=pk, usuario=request.user)
    form = LinkForm(request.POST or None, instance=link)
    if request.method == "POST" and form.is_valid():
        form.save()
        messages.success(request, "Link atualizado. O redirecionador passa a usar a mudança em até alguns segundos.")
        return redirect("detalhe_link", pk=link.pk)
    return render(request, "links/formulario.html", {"form": form, "link": link, "titulo_pagina": "Editar link"})


@login_required
@require_POST
def alternar_link(request, pk):
    link = get_object_or_404(Link, pk=pk, usuario=request.user)
    link.ativo = not link.ativo
    link.save(update_fields=["ativo", "atualizado_em"])
    messages.success(request, "Link ativado." if link.ativo else "Link desativado. Quem abrir verá “link desativado”.")
    destino = request.POST.get("proximo")
    if destino == "painel":
        return redirect("painel")
    return redirect("detalhe_link", pk=link.pk)


@login_required
def excluir_link(request, pk):
    link = get_object_or_404(Link, pk=pk, usuario=request.user)
    if request.method == "POST":
        codigo = link.codigo
        link.delete()
        messages.success(request, f"Link “{codigo}” excluído, com todas as estatísticas.")
        return redirect("painel")
    return render(request, "links/confirmar_exclusao.html", {"link": link})


def robots(request):
    return HttpResponse("User-agent: *\nDisallow: /\n", content_type="text/plain")
