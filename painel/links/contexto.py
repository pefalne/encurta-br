from django.conf import settings


def encurta(request):
    """Disponibiliza o endereço do redirecionador em todos os templates."""
    return {"ENCURTA_URL_BASE": settings.ENCURTA_URL_BASE}
